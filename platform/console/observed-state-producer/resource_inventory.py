"""Default, closed and bounded resource inventory (`openkubes.resource-inventory/v1`).

Lists exactly twelve kinds cluster-wide with the Producer's own read-only ServiceAccount and rebuilds every item
from a closed field list. Nothing else of a Kubernetes object is ever copied: no Secrets or ConfigMaps (never
read), annotations, env/envFrom, command/args, volumes, probes, managedFields, event messages or Pod/host IPs.
"""

import re
from time import monotonic
from urllib.error import HTTPError

from workload_inventory import IDENTIFIER, dns_name, integer, object_data

SCHEMA = "openkubes.resource-inventory/v1"
HEADER = "X-OpenKubes-Resource-Inventory"
# Request count and wall-clock budget for one collection; the Console's Pull reader waits at most 5 s in total.
MAX_REQUESTS = 32
DEADLINE_SECONDS = 3.0
# One list page may carry full objects (managedFields, node images), so the page bound is larger than the
# observation response cap but still small enough for the Producer's memory limit.
MAX_PAGE_BYTES = 4 * 1024 * 1024
LABELS, LABEL_KEY, LABEL_VALUE = 16, 63, 63
OWNER_REFS, CONTAINERS, PORTS, CONDITIONS, EXTERNAL, ACCESS_MODES = 4, 8, 16, 8, 4, 4
EVENT_READ_LIMIT = 1000

# key: (API collection path, page size, emitted item bound, namespaced)
KINDS = {
    "nodes": ("/api/v1/nodes", 100, 200, False),
    "namespaces": ("/api/v1/namespaces", 250, 500, False),
    "pods": ("/api/v1/pods", 100, 500, True),
    "deployments": ("/apis/apps/v1/deployments", 250, 500, True),
    "replicasets": ("/apis/apps/v1/replicasets", 250, 500, True),
    "statefulsets": ("/apis/apps/v1/statefulsets", 250, 500, True),
    "daemonsets": ("/apis/apps/v1/daemonsets", 250, 500, True),
    "services": ("/api/v1/services", 250, 500, True),
    "jobs": ("/apis/batch/v1/jobs", 250, 500, True),
    "cronjobs": ("/apis/batch/v1/cronjobs", 250, 500, True),
    "persistentvolumeclaims": ("/api/v1/persistentvolumeclaims", 250, 500, True),
    "events": ("/api/v1/events", 250, 200, True),
}

TIMESTAMP = re.compile(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?Z")
REASON = re.compile(r"[A-Za-z][A-Za-z0-9_.:-]{0,63}")
TOKEN = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.:/-]{0,63}")
QUANTITY = re.compile(r"[0-9][0-9.]{0,15}(?:[eE][0-9]{1,3}|[A-Za-z]{1,2})?")
LABEL_KEY_RE = re.compile(r"(?:[a-z0-9](?:[-a-z0-9.]{0,251}[a-z0-9])?/)?[A-Za-z0-9](?:[-A-Za-z0-9_.]{0,61}[A-Za-z0-9])?")
LABEL_VALUE_RE = re.compile(r"(?:[A-Za-z0-9](?:[-A-Za-z0-9_.]{0,61}[A-Za-z0-9])?)?")
IMAGE = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,255}")
SCHEDULE = re.compile(r"[A-Za-z0-9*/,?#@ -]{1,64}")
OS_IMAGE = re.compile(r"[A-Za-z0-9][ -~]{0,127}")
HOST = re.compile(r"[A-Za-z0-9][A-Za-z0-9.:-]{0,252}")
TRI_STATE = ("True", "False", "Unknown")
STATES = ("running", "waiting", "terminated")
NODE_CONDITIONS = ("Ready", "MemoryPressure", "DiskPressure", "PIDPressure")
ACCESS_MODE_VALUES = ("ReadWriteOnce", "ReadOnlyMany", "ReadWriteMany", "ReadWriteOncePod")


class Bounded:
    """Per-kind flag: set when any item or per-object list was cut to its bound."""

    def __init__(self):
        self.truncated = False

    def take(self, values, limit):
        if len(values) > limit:
            self.truncated = True
        return values[:limit]


def text(value, pattern):
    return value if isinstance(value, str) and pattern.fullmatch(value) else None


def timestamp(value):
    return text(value, TIMESTAMP)


def boolean(value):
    return value if type(value) is bool else None


def labels(value, bound):
    pairs = sorted(
        (key, item) for key, item in object_data(value).items()
        if isinstance(key, str) and len(key) <= LABEL_KEY and LABEL_KEY_RE.fullmatch(key)
        and isinstance(item, str) and len(item) <= LABEL_VALUE and LABEL_VALUE_RE.fullmatch(item)
    )
    return dict(bound.take(pairs, LABELS))


def condition_status(resource, kind):
    for condition in object_data(resource.get("status")).get("conditions") or []:
        if object_data(condition).get("type") == kind:
            return condition.get("status") if condition.get("status") in TRI_STATE else "Unknown"
    return "Unknown"


def common(resource, namespaced, bound, *, owners=True):
    metadata = object_data(resource.get("metadata"))
    name, uid, namespace = metadata.get("name"), metadata.get("uid"), metadata.get("namespace")
    if not dns_name(name) or not isinstance(uid, str) or not IDENTIFIER.fullmatch(uid):
        return None
    if namespaced != (namespace is not None) or (namespaced and not dns_name(namespace)):
        return None
    item = {"name": name, **({"namespace": namespace} if namespaced else {}), "uid": uid,
            "createdAt": timestamp(metadata.get("creationTimestamp")), "labels": labels(metadata.get("labels"), bound)}
    if owners:
        refs = [
            {"kind": ref.get("kind"), "name": ref.get("name"), "uid": ref.get("uid")}
            for ref in metadata.get("ownerReferences") or [] if isinstance(ref, dict)
            and text(ref.get("kind"), REASON) and dns_name(ref.get("name"))
            and isinstance(ref.get("uid"), str) and IDENTIFIER.fullmatch(ref["uid"])
        ]
        item["ownerRefs"] = bound.take(refs, OWNER_REFS)
    return item


def quantities(value):
    data = object_data(value)
    return {key: text(data.get(key), QUANTITY) for key in ("cpu", "memory", "pods")}


def node(resource, bound):
    item = common(resource, False, bound, owners=False)
    if item is None:
        return None
    metadata, spec, status = (object_data(resource.get(key)) for key in ("metadata", "spec", "status"))
    info = object_data(status.get("nodeInfo"))
    prefix = "node-role.kubernetes.io/"
    roles = sorted(key[len(prefix):] for key in object_data(metadata.get("labels"))
                   if isinstance(key, str) and key.startswith(prefix) and dns_name(key[len(prefix):]))
    conditions = {object_data(c).get("type"): c for c in status.get("conditions") or [] if isinstance(c, dict)}
    taints = spec.get("taints")
    return {**item, "ready": condition_status(resource, "Ready"), "unschedulable": spec.get("unschedulable") is True,
            "roles": bound.take(roles, LABELS), "kubeletVersion": text(info.get("kubeletVersion"), TOKEN),
            "osImage": text(info.get("osImage"), OS_IMAGE),
            "architecture": text(info.get("architecture"), TOKEN),
            "capacity": quantities(status.get("capacity")), "allocatable": quantities(status.get("allocatable")),
            "conditions": [{"type": kind, "status": conditions[kind].get("status")
                            if conditions[kind].get("status") in TRI_STATE else "Unknown"}
                           for kind in NODE_CONDITIONS if kind in conditions],
            "taintCount": len(taints) if isinstance(taints, list) else 0}


def namespace(resource, bound):
    item = common(resource, False, bound, owners=False)
    if item is None:
        return None
    phase = object_data(resource.get("status")).get("phase")
    return {**item, "phase": phase if phase in ("Active", "Terminating") else None}


def containers(resource, bound):
    specs = [object_data(c) for c in object_data(resource.get("spec")).get("containers") or []]
    statuses = {object_data(s).get("name"): object_data(s)
                for s in object_data(resource.get("status")).get("containerStatuses") or []}
    result = []
    for spec in bound.take(specs, CONTAINERS):
        name = spec.get("name")
        if not isinstance(name, str) or not dns_name(name):
            continue
        status = statuses.get(name, {})
        states = object_data(status.get("state"))
        declared = [state for state in STATES if isinstance(states.get(state), dict)]
        state = declared[0] if len(declared) == 1 else "unknown"
        image = status.get("image") or spec.get("image")
        # A registry user:password@host prefix is never a valid image reference; refuse it rather than redact.
        if not isinstance(image, str) or not IMAGE.fullmatch(image) or "@" in image.split("/", 1)[0]:
            image = None
        result.append({"name": name, "image": image, "ready": boolean(status.get("ready")),
                       "restarts": integer(status.get("restartCount")), "state": state,
                       "reason": text(object_data(states.get(state)).get("reason"), REASON)})
    return result


def pod(resource, bound):
    item = common(resource, True, bound)
    if item is None:
        return None
    spec, status = object_data(resource.get("spec")), object_data(resource.get("status"))
    listed = containers(resource, bound)
    phase = status.get("phase")
    return {**item, "phase": phase if phase in ("Pending", "Running", "Succeeded", "Failed", "Unknown") else "Unknown",
            "ready": condition_status(resource, "Ready"), "nodeName": spec.get("nodeName") if dns_name(spec.get("nodeName")) else None,
            "qosClass": status.get("qosClass") if status.get("qosClass") in ("Guaranteed", "Burstable", "BestEffort") else None,
            "restarts": sum(c["restarts"] or 0 for c in listed), "containers": listed}


def counts(status, mapping):
    return {key: integer(status.get(field, 0)) for key, field in mapping.items()}


def deployment(resource, bound):
    item = common(resource, True, bound)
    if item is None:
        return None
    spec, status = object_data(resource.get("spec")), object_data(resource.get("status"))
    conditions = [
        {"type": text(c.get("type"), REASON), "status": c.get("status") if c.get("status") in TRI_STATE else "Unknown",
         "reason": text(c.get("reason"), REASON)}
        for c in status.get("conditions") or [] if isinstance(c, dict)
    ]
    return {**item, "replicas": {"desired": integer(spec.get("replicas", 1)),
                                 **counts(status, {"ready": "readyReplicas", "available": "availableReplicas",
                                                   "updated": "updatedReplicas"})},
            "strategy": text(object_data(spec.get("strategy")).get("type"), REASON),
            "conditions": bound.take(conditions, CONDITIONS)}


def replicaset(resource, bound):
    item = common(resource, True, bound)
    if item is None:
        return None
    spec, status = object_data(resource.get("spec")), object_data(resource.get("status"))
    return {**item, "replicas": {"desired": integer(spec.get("replicas", 1)),
                                 **counts(status, {"ready": "readyReplicas", "available": "availableReplicas"})}}


def statefulset(resource, bound):
    item = common(resource, True, bound)
    if item is None:
        return None
    spec, status = object_data(resource.get("spec")), object_data(resource.get("status"))
    return {**item, "replicas": {"desired": integer(spec.get("replicas", 1)),
                                 **counts(status, {"ready": "readyReplicas", "current": "currentReplicas",
                                                   "updated": "updatedReplicas"})},
            "serviceName": spec.get("serviceName") if dns_name(spec.get("serviceName")) else None}


def daemonset(resource, bound):
    item = common(resource, True, bound)
    if item is None:
        return None
    return {**item, "scheduled": counts(object_data(resource.get("status")), {
        "desired": "desiredNumberScheduled", "current": "currentNumberScheduled", "ready": "numberReady",
        "available": "numberAvailable", "misscheduled": "numberMisscheduled"})}


def service(resource, bound):
    item = common(resource, True, bound)
    if item is None:
        return None
    spec = object_data(resource.get("spec"))
    ports = []
    for port in spec.get("ports") or []:
        port = object_data(port)
        target = port.get("targetPort")
        ports.append({"name": port.get("name") if dns_name(port.get("name")) else None, "port": integer(port.get("port")),
                      "protocol": port.get("protocol") if port.get("protocol") in ("TCP", "UDP", "SCTP") else None,
                      "targetPort": integer(target) if type(target) is int else target if dns_name(target) else None})
    ingress = object_data(object_data(resource.get("status")).get("loadBalancer")).get("ingress") or []
    external = [entry.get(key) for entry in ingress if isinstance(entry, dict) for key in ("ip", "hostname") if entry.get(key)]
    external += spec.get("externalIPs") or []
    cluster_ip = spec.get("clusterIP")
    return {**item, "type": spec.get("type") if spec.get("type") in ("ClusterIP", "NodePort", "LoadBalancer", "ExternalName") else None,
            "clusterIP": cluster_ip if cluster_ip == "None" or text(cluster_ip, HOST) else None,
            "ports": bound.take(ports, PORTS), "selector": labels(spec.get("selector"), bound),
            "external": bound.take([value for value in external if text(value, HOST)], EXTERNAL)}


def job(resource, bound):
    item = common(resource, True, bound)
    if item is None:
        return None
    spec, status = object_data(resource.get("spec")), object_data(resource.get("status"))
    return {**item, "completions": integer(spec.get("completions")),
            **counts(status, {"active": "active", "succeeded": "succeeded", "failed": "failed"}),
            "startTime": timestamp(status.get("startTime")), "completionTime": timestamp(status.get("completionTime"))}


def cronjob(resource, bound):
    item = common(resource, True, bound)
    if item is None:
        return None
    spec, status = object_data(resource.get("spec")), object_data(resource.get("status"))
    active = status.get("active")
    return {**item, "schedule": text(spec.get("schedule"), SCHEDULE), "suspend": spec.get("suspend") is True,
            "lastScheduleTime": timestamp(status.get("lastScheduleTime")),
            "active": len(active) if isinstance(active, list) else 0}


def claim(resource, bound):
    item = common(resource, True, bound)
    if item is None:
        return None
    spec, status = object_data(resource.get("spec")), object_data(resource.get("status"))
    modes = [mode for mode in spec.get("accessModes") or [] if mode in ACCESS_MODE_VALUES]
    phase = status.get("phase")
    return {**item, "phase": phase if phase in ("Pending", "Bound", "Lost") else None,
            "storageClass": spec.get("storageClassName") if dns_name(spec.get("storageClassName")) else None,
            "capacity": text(object_data(status.get("capacity")).get("storage"), QUANTITY),
            "accessModes": bound.take(modes, ACCESS_MODES)}


def event(resource, bound):
    item = common(resource, True, bound, owners=False)
    if item is None:
        return None
    subject = object_data(resource.get("involvedObject"))
    series = object_data(resource.get("series"))
    seen = next(filter(None, map(timestamp, (resource.get("lastTimestamp"), series.get("lastObservedTime"),
                                             resource.get("eventTime"), resource.get("firstTimestamp"),
                                             object_data(resource.get("metadata")).get("creationTimestamp")))), None)
    return {**item, "type": resource.get("type") if resource.get("type") in ("Normal", "Warning") else None,
            "reason": text(resource.get("reason"), REASON),
            "count": integer(resource.get("count")) or integer(series.get("count")), "lastSeen": seen,
            "object": {"kind": text(subject.get("kind"), REASON),
                       "name": subject.get("name") if dns_name(subject.get("name")) else None,
                       "namespace": subject.get("namespace") if dns_name(subject.get("namespace")) else None}}


BUILDERS = {
    "nodes": node, "namespaces": namespace, "pods": pod, "deployments": deployment, "replicasets": replicaset,
    "statefulsets": statefulset, "daemonsets": daemonset, "services": service, "jobs": job, "cronjobs": cronjob,
    "persistentvolumeclaims": claim, "events": event,
}


def order_events(items):
    # Warnings first, then newest first (RFC 3339 Z strings sort chronologically), then a stable identity.
    items.sort(key=lambda item: (item["namespace"], item["name"]))
    items.sort(key=lambda item: item["lastSeen"] or "", reverse=True)
    items.sort(key=lambda item: item["type"] != "Warning")


def collect(client, *, clock=monotonic, deadline_seconds=DEADLINE_SECONDS, max_requests=MAX_REQUESTS):
    """Return the `kinds` map. A kind that cannot be listed is `forbidden` or `unavailable`, never an empty list."""
    deadline = clock() + deadline_seconds
    requests_left = max_requests
    kinds = {}
    for key, (path, page, limit, namespaced) in KINDS.items():
        read_limit = EVENT_READ_LIMIT if key == "events" else limit
        raw, token, status = [], None, "observed"
        incomplete = False
        while True:
            remaining = deadline - clock()
            if requests_left == 0 or remaining <= 0:
                incomplete = True
                break
            requests_left -= 1
            try:
                listing = client.list_resource_page(path, min(page, read_limit - len(raw)), token,
                                                    timeout=remaining, max_bytes=MAX_PAGE_BYTES)
                items = listing.get("items")
                if not isinstance(items, list):
                    raise ValueError("Incompatible list response.")
            except HTTPError as error:
                code = error.code
                error.close()
                status = "forbidden" if code in (401, 403) else "unavailable"
                break
            except (OSError, ValueError, RuntimeError):
                status = "unavailable"
                break
            raw.extend(item for item in items if isinstance(item, dict))
            token = object_data(listing.get("metadata")).get("continue")
            if not token:
                break
            if len(raw) >= read_limit:
                incomplete = True
                break
        if not raw and (status != "observed" or incomplete):
            # Nothing read: report why, never an empty list that could be mistaken for "no objects".
            kinds[key] = {"status": status if status != "observed" else "unavailable", "truncated": False}
            continue
        bound = Bounded()
        bound.truncated = incomplete or status != "observed"
        built = [item for item in (BUILDERS[key](resource, bound) for resource in raw) if item is not None]
        if key == "events":
            order_events(built)
        elif namespaced:
            built.sort(key=lambda item: (item["namespace"], item["name"]))
        else:
            built.sort(key=lambda item: item["name"])
        kinds[key] = {"status": "observed", "truncated": False, "items": bound.take(built, limit)}
        kinds[key]["truncated"] = bound.truncated
    return kinds


def observe(client, cluster_id, observed_at, **options):
    kinds = collect(client, **options)
    status = "observed" if any(kind["status"] == "observed" for kind in kinds.values()) else "unavailable"
    return {"schema": SCHEMA, "clusterId": cluster_id, "observedAt": observed_at, "status": status, "kinds": kinds}


def fit(snapshot, budget, serialized_size):
    """Drop trailing items from the largest observed kind until the whole snapshot fits the transport budget."""
    inventory = snapshot["data"].get("resourceInventory")
    if not inventory:
        return
    while serialized_size(snapshot) > budget:
        kinds = [kind for kind in inventory["kinds"].values() if kind.get("items")]
        if not kinds:
            snapshot["data"].pop("resourceInventory")
            return
        largest = max(kinds, key=lambda kind: len(kind["items"]))
        # Halve the excess quickly; a large cluster otherwise needs thousands of full re-serializations.
        excess = serialized_size(snapshot) - budget
        per_item = max(1, serialized_size(largest["items"]) // len(largest["items"]))
        drop = max(1, min(len(largest["items"]), excess // per_item + 1))
        del largest["items"][-drop:]
        largest["truncated"] = True
