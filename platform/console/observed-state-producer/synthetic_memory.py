"""One loopback-only Prometheus observation for a reserved Kind fixture."""

from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from http.client import HTTPConnection, HTTPException
import json
import re
import socket
from threading import Timer
from time import monotonic
from urllib.parse import urlencode

from synthetic_logs import NAMESPACE, current_container, owned_pod
from workload_inventory import DNS_LABEL, IDENTIFIER

HEADER = "X-OpenKubes-Synthetic-Memory-Uid"
DEPLOYMENT = "wp14-metrics"
CLUSTER = "okai-wp06-a"
METRIC = "container_memory_working_set_bytes"
SOURCE = "prometheus-development-unverified"
THRESHOLD_BYTES = 48 * 1024 * 1024
MAX_BYTES = 8192
MAX_AGE = timedelta(seconds=25)


@dataclass(frozen=True)
class SyntheticMemoryTarget:
    cluster_uid: str
    deployment_uid: str
    pod: str
    pod_uid: str
    port: int
    namespace: str = NAMESPACE
    deployment: str = DEPLOYMENT
    container: str = "fixture"

    def __post_init__(self):
        if (self.namespace != NAMESPACE or self.deployment != DEPLOYMENT
                or self.container != "fixture"
                or not isinstance(self.pod, str) or not DNS_LABEL.fullmatch(self.pod)
                or not self.pod.startswith(DEPLOYMENT + "-")
                or type(self.port) is not int or not 1024 <= self.port <= 65535
                or not all(isinstance(uid, str) and IDENTIFIER.fullmatch(uid)
                           for uid in (self.cluster_uid, self.deployment_uid, self.pod_uid))):
            raise ValueError("Synthetic memory target is outside the Kind fixture scope.")


def read_series(target, deadline):
    selector = f'namespace="{target.namespace}",pod="{target.pod}",container="{target.container}"'
    query = urlencode({"query": METRIC + "{" + selector + "}[60s]", "timeout": "1s"})
    remaining = deadline - monotonic()
    if remaining <= 0:
        raise TimeoutError("Synthetic metric deadline expired.")
    connection = HTTPConnection("127.0.0.1", target.port, timeout=remaining)
    try:
        # Keep the existing source strictly loopback and bound response IO as well as connect.
        connection.connect()
        peer = connection.sock
        timeout = Timer(max(0, deadline - monotonic()), interrupt, args=(peer,))
        timeout.daemon = True
        timeout.start()
        try:
            connection.request("GET", "/api/v1/query?" + query, headers={"Accept": "application/json"})
            with connection.getresponse() as response:
                if response.status != 200 or response.headers.get_content_type() != "application/json":
                    raise ValueError("Unexpected synthetic metric response.")
                raw = response.read(MAX_BYTES + 1)
        finally:
            timeout.cancel()
        if len(raw) > MAX_BYTES or monotonic() >= deadline:
            raise ValueError("Synthetic metric response exceeded its bound.")
        return json.loads(raw)
    finally:
        connection.close()


def interrupt(peer):
    try:
        peer.shutdown(socket.SHUT_RDWR)
    except OSError:
        pass


def summarize(payload, target, instance, started, sampled):
    if payload["status"] != "success" or payload["data"]["resultType"] != "matrix" or payload.get("warnings"):
        return None
    series = payload["data"]["result"]
    if not isinstance(series, list) or len(series) != 1:
        return None
    row, = series
    labels = row["metric"]
    cgroup = labels["id"]
    uid = re.escape(target.pod_uid.replace("-", "_"))
    runtime, _, runtime_id = instance.partition("://")
    if (runtime != "containerd" or not re.fullmatch(r"[a-f0-9]{64}", runtime_id)
            or (labels["__name__"], labels["namespace"], labels["pod"], labels["container"]) !=
               (METRIC, target.namespace, target.pod, target.container)
            or not re.fullmatch(rf"/(?:[^/]+/)*[^/]*pod{uid}\.slice/cri-containerd-{runtime_id}\.scope", cgroup)):
        return None
    if not 2 <= len(row["values"]) <= 3:
        return None
    times, counts = [], []
    for seconds, value in row["values"]:
        if type(seconds) not in (int, float) or not isinstance(value, str) or not re.fullmatch(r"[0-9]{1,9}", value):
            return None
        stamp = datetime.fromtimestamp(seconds, timezone.utc)
        if not max(started, sampled - timedelta(seconds=60)) <= stamp <= sampled:
            return None
        times.append(stamp)
        counts.append(int(value))
    if sorted(set(times)) != times or sampled - times[-1] > MAX_AGE:
        return None
    return times, counts


def observe_memory(client, target, inventory, cluster_uid, now, parse_timestamp, format_timestamp):
    if cluster_uid != target.cluster_uid or inventory["status"] != "observed":
        return {"status": "unavailable"}
    matches = [item for item in inventory["deployments"]
               if (item["namespace"], item["name"]) == (target.namespace, target.deployment)]
    parent = owned_pod(matches[0], target) if len(matches) == 1 else None
    if parent is None:
        return {"status": "unavailable"}
    deadline = monotonic() + 2
    path = f"/api/v1/namespaces/{target.namespace}/pods/{target.pod}"

    def container_snapshot():
        resource = client.read_synthetic_log_metadata(path, deadline)
        configured = [row for row in resource["spec"]["containers"] if row["name"] == target.container]
        if len(configured) != 1 or configured[0]["resources"]["limits"]["memory"] != "64Mi":
            raise ValueError("Synthetic fixture memory limit differs.")
        return current_container(resource, target, parent, parse_timestamp)

    try:
        instance, started = container_snapshot()
        payload = read_series(target, deadline)
        sampled = now()
        if container_snapshot() != (instance, started) or monotonic() >= deadline:
            return {"status": "unavailable"}
        summary = summarize(payload, target, instance, started, sampled)
        if summary is None:
            return {"status": "partial"}
        times, counts = summary
        return {
            "status": "observed", "source": SOURCE, "unit": "bytes", "namespace": target.namespace,
            "deployment": target.deployment, "deploymentUid": target.deployment_uid,
            "pod": target.pod, "podUid": target.pod_uid, "container": target.container,
            "firstAt": format_timestamp(times[0]), "lastAt": format_timestamp(times[-1]),
            "sampleCount": len(times), "high": max(counts) >= THRESHOLD_BYTES,
            "low": min(counts) < THRESHOLD_BYTES,
        }
    except (OSError, ValueError, RuntimeError, HTTPException, TypeError, KeyError, AttributeError, OverflowError):
        return {"status": "unavailable"}
