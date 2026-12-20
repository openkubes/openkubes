"""Bounded, read-only observations of Deployments and their owned workloads."""

import re
from datetime import timezone
from time import monotonic
from urllib.parse import quote
from urllib.error import HTTPError

SCHEMA = "openkubes.workload-inventory/v1"
DNS_LABEL = re.compile(r"[a-z0-9](?:[-a-z0-9]{0,61}[a-z0-9])?")
IDENTIFIER = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:-]{0,127}")
STATES = ("running", "waiting", "terminated")
PHASES = ("Pending", "Running", "Succeeded", "Failed", "Unknown")
REASONS = frozenset({
    "BackOff", "Failed", "FailedCreate", "FailedMount", "FailedScheduling", "Killing",
    "Pulled", "Pulling", "Scheduled", "ScalingReplicaSet", "Started", "SuccessfulCreate",
    "Unhealthy", "CrashLoopBackOff", "ContainerCreating", "ErrImagePull", "ImagePullBackOff",
    "CreateContainerConfigError", "OOMKilled", "Completed", "Error", "PodInitializing",
})


def object_data(value):
    return value if isinstance(value, dict) else {}


def integer(value):
    return value if type(value) is int and 0 <= value <= 2147483647 else None


def dns_name(value):
    return isinstance(value, str) and len(value) <= 253 and all(DNS_LABEL.fullmatch(label) for label in value.split("."))


def identity(resource, namespace, *, name_validator=dns_name):
    metadata = object_data(resource.get("metadata"))
    if metadata.get("namespace") != namespace:
        return None
    name, uid, version = (metadata.get(key) for key in ("name", "uid", "resourceVersion"))
    if not name_validator(name):
        return None
    if any(not isinstance(value, str) or not IDENTIFIER.fullmatch(value) for value in (uid, version)):
        return None
    return {"name": name, "uid": uid, "resourceVersion": version}


def controller(resource, kind):
    refs = object_data(resource.get("metadata")).get("ownerReferences")
    if not isinstance(refs, list):
        return None
    owners = [ref for ref in refs if isinstance(ref, dict) and ref.get("controller") is True]
    if len(owners) != 1 or owners[0].get("kind") != kind or owners[0].get("apiVersion") != "apps/v1":
        return None
    return owners[0].get("uid"), owners[0].get("name")


def container_status(resource):
    statuses = object_data(resource.get("status")).get("containerStatuses", [])
    if not isinstance(statuses, list) or len(statuses) > 8:
        raise ValueError("Invalid bounded container statuses.")
    names = set()
    containers = []
    for raw in statuses:
        name = object_data(raw).get("name")
        if not isinstance(name, str) or not DNS_LABEL.fullmatch(name) or name in names:
            raise ValueError("Invalid container status identity.")
        names.add(name)
        states = object_data(raw.get("state"))
        declared = [state for state in STATES if isinstance(states.get(state), dict)]
        state = declared[0] if len(declared) == 1 else "unknown"
        reason = object_data(states.get(state)).get("reason")
        containers.append({
            "name": name, "state": state,
            "reason": reason if isinstance(reason, str) and reason in REASONS else None,
            "ready": raw["ready"] if type(raw.get("ready")) is bool else None,
            "restartCount": integer(raw.get("restartCount")),
        })
    return containers


def scoped_events(events, namespace, kind, target, parse_timestamp):
    result = []
    for event in events:
        subject = object_data(event.get("involvedObject"))
        if (subject.get("kind"), subject.get("namespace"), subject.get("name"), subject.get("uid")) != (
            kind, namespace, target["name"], target["uid"],
        ):
            continue
        metadata = object_data(event.get("metadata"))
        uid = metadata.get("uid")
        category = event.get("type")
        if metadata.get("namespace") != namespace or not isinstance(uid, str) or not IDENTIFIER.fullmatch(uid) or category not in ("Normal", "Warning"):
            continue
        reason = event.get("reason")
        stamp = event.get("eventTime") or event.get("lastTimestamp") or event.get("firstTimestamp")
        try:
            stamp = parse_timestamp(stamp).astimezone(timezone.utc).isoformat().replace("+00:00", "Z")
        except (ValueError, TypeError):
            stamp = None
        result.append({
            "uid": uid, "type": category,
            "reason": reason if isinstance(reason, str) and reason in REASONS else None,
            "observedAt": stamp, "count": integer(event.get("count")),
        })
    return result


def bounded_items(value, limit):
    metadata, items = value.get("metadata"), value.get("items")
    if (not isinstance(metadata, dict) or metadata.get("continue") or not isinstance(items, list)
            or len(items) > limit or any(not isinstance(item, dict) for item in items)):
        raise ValueError("Inventory collection is incomplete or exceeds its bound.")
    return items


def event_reader(client, parse_timestamp, clock=monotonic):
    # Keep optional Event reads within the observation deadline even for a busy namespace.
    deadline = clock() + 1
    queries_left = 16

    def read(namespace, kind, target):
        nonlocal queries_left
        remaining = deadline - clock()
        if queries_left == 0 or remaining <= 0:
            return None
        queries_left -= 1
        try:
            response = client.get_inventory_events(namespace, target["uid"], 20, remaining)
            return scoped_events(bounded_items(response, 20), namespace, kind, target, parse_timestamp)
        except HTTPError as error:
            error.close()
            return None
        except (OSError, ValueError, RuntimeError):
            return None

    return read


def namespace_inventory(collection, namespace, deployment_readiness, ready_condition, read_events):
    replica_sets, pods, deployments = collection
    result = []
    for deployment in deployments:
        target = identity(deployment, namespace)
        if not target:
            raise ValueError("Invalid Deployment identity in inventory scope.")
        deployment_events = read_events(namespace, "Deployment", target)
        sets = {}
        for resource in replica_sets:
            replica_set = identity(resource, namespace)
            if replica_set and controller(resource, "Deployment") == (target["uid"], target["name"]):
                readiness, _, _ = deployment_readiness(resource)
                sets[(replica_set["uid"], replica_set["name"])] = {**replica_set, "readiness": readiness}
        owned_pods = []
        for resource in pods:
            parent = controller(resource, "ReplicaSet")
            pod = identity(resource, namespace)
            if not pod or parent not in sets:
                continue
            phase = object_data(resource.get("status")).get("phase")
            owned_pods.append({
                **pod,
                "replicaSet": sets[parent]["name"],
                "replicaSetUid": sets[parent]["uid"],
                "phase": phase if phase in PHASES else "Unknown",
                "readiness": ready_condition(resource)[0],
                "containers": container_status(resource),
                "events": read_events(namespace, "Pod", pod),
            })
        readiness, desired, available = deployment_readiness(deployment)
        result.append({
            **target, "namespace": namespace, "readiness": readiness,
            "desiredReplicas": integer(desired), "availableReplicas": integer(available),
            "replicaSets": sorted(sets.values(), key=lambda item: item["name"]),
            "pods": sorted(owned_pods, key=lambda item: item["name"]),
            "events": deployment_events,
        })
    return result


def inventory_scope(value):
    if not isinstance(value, dict) or not 1 <= len(value) <= 3:
        raise ValueError("Inventory requires one to three explicit namespaces.")
    result = {}
    for namespace, names in value.items():
        if (not DNS_LABEL.fullmatch(namespace) or not isinstance(names, list) or not 1 <= len(names) <= 8
                or any(not dns_name(name) for name in names)
                or len(set(names)) != len(names)):
            raise ValueError("Inventory requires one to eight distinct named Deployments per namespace.")
        result[namespace] = tuple(names)
    return result


def read_namespace(client, namespace, names):
    encoded = quote(namespace, safe="")
    apps, core = f"/apis/apps/v1/namespaces/{encoded}", f"/api/v1/namespaces/{encoded}"

    deployments = [client.read_workload_deployment(namespace, name) for name in names]
    if [object_data(dep.get("metadata")).get("name") for dep in deployments] != list(names):
        raise ValueError("Inventory Deployment identity differs from its configured scope.")
    return (bounded_items(client.get_inventory_collection(f"{apps}/replicasets", 24), 24),
            bounded_items(client.get_inventory_collection(f"{core}/pods", 40), 40), deployments)
