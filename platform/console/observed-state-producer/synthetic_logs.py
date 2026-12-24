"""One local synthetic log signal. Raw log bytes never enter the projection."""

from dataclasses import dataclass
from datetime import timedelta
import re
from time import monotonic
from urllib.parse import quote, urlencode

from workload_inventory import DNS_LABEL, IDENTIFIER, controller, identity, object_data

HEADER = "X-OpenKubes-Synthetic-Log-Uid"
NAMESPACE = "okai-diagnostics-synthetic"
MARKER = "WP14_SYNTHETIC_STARTUP_BLOCKED_V1"
CONTAINER_ID = re.compile(r"(containerd|cri-o|docker)://[a-f0-9]{64}")
LOG_TIME = re.compile(r"(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(?:\.(\d{1,9}))?Z")
LOOKBACK = timedelta(seconds=30)
MAX_LINES = 20
MAX_BYTES = 8192
BUDGET = 2


@dataclass(frozen=True)
class SyntheticLogTarget:
    cluster_uid: str
    namespace: str
    deployment: str
    deployment_uid: str
    pod: str
    pod_uid: str
    container: str

    def __post_init__(self):
        if (self.namespace != NAMESPACE or self.deployment != "wp14-log"
                or not isinstance(self.pod, str) or not DNS_LABEL.fullmatch(self.pod)
                or not self.pod.startswith("wp14-log-") or self.container != "fixture"
                or not all(isinstance(value, str) and IDENTIFIER.fullmatch(value)
                           for value in (self.cluster_uid, self.deployment_uid, self.pod_uid))):
            raise ValueError("Synthetic log target is outside the local fixture scope.")


def owned_pod(deployment, target):
    if (deployment["uid"], deployment["namespace"], deployment["name"]) != (
        target.deployment_uid, target.namespace, target.deployment,
    ):
        return None
    pods = [pod for pod in deployment["pods"] if (pod["name"], pod["uid"]) == (target.pod, target.pod_uid)]
    if len(pods) != 1:
        return None
    pod, = pods
    parents = [rs for rs in deployment["replicaSets"]
               if (rs["name"], rs["uid"]) == (pod["replicaSet"], pod["replicaSetUid"])]
    return parents[0] if len(parents) == 1 else None


def current_container(resource, target, owner, parse_timestamp):
    pod = identity(resource, target.namespace)
    if (not pod or (pod["name"], pod["uid"]) != (target.pod, target.pod_uid)
            or object_data(resource.get("metadata")).get("deletionTimestamp")
            or controller(resource, "ReplicaSet") != (owner["uid"], owner["name"])):
        raise ValueError("Synthetic Pod identity changed.")
    containers = object_data(resource.get("status")).get("containerStatuses", [])
    matches = [item for item in containers if item.get("name") == target.container]
    if len(matches) != 1:
        raise ValueError("Synthetic container identity is missing or ambiguous.")
    container, = matches
    container_id = container.get("containerID")
    started_at = object_data(object_data(container.get("state")).get("running")).get("startedAt")
    if not isinstance(container_id, str) or not CONTAINER_ID.fullmatch(container_id):
        raise ValueError("Synthetic container is not identified.")
    return container_id, parse_timestamp(started_at)


def marker_time(raw, start, end, started_at, parse_timestamp):
    # At either server cap we cannot tell whether data was dropped. Do not infer absence.
    if len(raw) >= MAX_BYTES or (raw and not raw.endswith(b"\n")):
        raise ValueError("Synthetic log byte coverage is incomplete.")
    lines = raw.decode("utf-8").split("\n")[:-1]
    if len(lines) >= MAX_LINES:
        raise ValueError("Synthetic log line coverage is incomplete.")
    matches = []
    for line in lines:
        stamp, separator, content = line.partition(" ")
        match = LOG_TIME.fullmatch(stamp)
        if not separator or match is None:
            raise ValueError("Synthetic log timestamp is invalid.")
        # Kubernetes logs can use nanosecond precision; the observation contract uses microseconds.
        fraction = (match[2] or "")[:6]
        time = parse_timestamp(match[1] + ("." + fraction if fraction else "") + "Z")
        if not max(start, started_at) <= time <= end:
            raise ValueError("Synthetic log timestamp is outside the sampled interval.")
        if content == MARKER:
            matches.append(time)
    return max(matches, default=None)


def observe_synthetic_log(client, target, inventory, cluster_uid, now, parse_timestamp, format_timestamp):
    if cluster_uid != target.cluster_uid or inventory["status"] != "observed":
        return {"status": "unavailable"}
    matches = [item for item in inventory["deployments"]
               if (item["namespace"], item["name"]) == (target.namespace, target.deployment)]
    parent = owned_pod(matches[0], target) if len(matches) == 1 else None
    if parent is None:
        return {"status": "unavailable"}
    deadline = monotonic() + BUDGET
    namespace = quote(target.namespace, safe="")
    pod_path = f"/api/v1/namespaces/{namespace}/pods/{quote(target.pod, safe='')}"
    rs_path = f"/apis/apps/v1/namespaces/{namespace}/replicasets/{quote(parent['name'], safe='')}"
    deployment_path = f"/apis/apps/v1/namespaces/{namespace}/deployments/{quote(target.deployment, safe='')}"

    def verify_owners():
        rs = client.read_synthetic_log_metadata(rs_path, deadline)
        deployment = identity(client.read_synthetic_log_metadata(deployment_path, deadline), target.namespace)
        rs_identity = identity(rs, target.namespace)
        if (not rs_identity or (rs_identity["name"], rs_identity["uid"]) != (parent["name"], parent["uid"])
                or controller(rs, "Deployment") != (target.deployment_uid, target.deployment)
                or not deployment or (deployment["name"], deployment["uid"], deployment["resourceVersion"]) !=
                   (target.deployment, target.deployment_uid, matches[0]["resourceVersion"])):
            raise ValueError("Synthetic workload ownership changed.")

    try:
        verify_owners()
        instance, started_at = current_container(client.read_synthetic_log_metadata(pod_path, deadline), target, parent, parse_timestamp)
        started = now()
        lower = started - LOOKBACK
        query = urlencode({"container": target.container, "timestamps": "true", "follow": "false",
                           "previous": "false", "sinceTime": format_timestamp(lower),
                           "tailLines": MAX_LINES, "limitBytes": MAX_BYTES})
        raw = client.read_synthetic_log(f"{pod_path}/log?{query}", deadline, MAX_BYTES)
        sampled = now()
        if current_container(client.read_synthetic_log_metadata(pod_path, deadline), target, parent, parse_timestamp) != (instance, started_at):
            raise ValueError("Synthetic container instance changed.")
        verify_owners()
        if monotonic() >= deadline:
            raise TimeoutError("Synthetic log budget exhausted.")
        stamp = marker_time(raw, lower, sampled, started_at, parse_timestamp)
        if stamp is None:
            return {"status": "partial"}
        return {"status": "observed", "namespace": target.namespace, "deployment": target.deployment,
                "deploymentUid": target.deployment_uid, "pod": target.pod, "podUid": target.pod_uid,
                "container": target.container, "containerId": instance, "containerStartedAt": format_timestamp(started_at),
                "markerAt": format_timestamp(stamp), "sampleStart": format_timestamp(lower), "sampleEnd": format_timestamp(sampled),
                "signal": "synthetic_startup_blocked"}
    except (OSError, ValueError, RuntimeError, TypeError, KeyError, AttributeError):
        return {"status": "unavailable"}
