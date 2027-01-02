"""Current CPU and memory usage from the Kubernetes Metrics API (metrics-server), an optional part of the resource inventory.

One NodeMetrics and one PodMetrics LIST. Pod usage is summed per namespace here: no Pod or container name, label or
per-Pod value leaves the cluster. A value that metrics-server does not report stays absent: it is never 0 and never estimated.
"""

from decimal import Decimal
import re
from time import monotonic
from urllib.error import HTTPError

from workload_inventory import DNS_LABEL, dns_name, object_data

SOURCE = "metrics-server"
NODES_PATH = "/apis/metrics.k8s.io/v1beta1/nodes"
PODS_PATH = "/apis/metrics.k8s.io/v1beta1/pods"
# Own wall-clock budget, spent only after the inventory kinds were collected: a slow metrics-server never costs a kind.
DEADLINE_SECONDS = 1.0
# metrics-server ignores `limit` and never pages, so the response size is the only read bound.
MAX_BYTES = 4 * 1024 * 1024
NAMESPACES = 500
MAX_AMOUNT = 10 ** 18

TIMESTAMP = re.compile(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?Z")
WINDOW = re.compile(r"(?=\d)(?:(\d{1,3})h)?(?:(\d{1,2})m)?(?:(\d{1,2}(?:\.\d{1,9})?)s)?")
QUANTITY = re.compile(r"(\d{1,20}(?:\.\d{1,9})?)(n|u|m|k|M|G|T|P|E|Ki|Mi|Gi|Ti|Pi|Ei)?")
SCALE = {None: Decimal(1), "n": Decimal("1e-9"), "u": Decimal("1e-6"), "m": Decimal("1e-3"),
         **{unit: Decimal(1000) ** power for power, unit in enumerate(("k", "M", "G", "T", "P", "E"), 1)},
         **{unit: Decimal(1024) ** power for power, unit in enumerate(("Ki", "Mi", "Gi", "Ti", "Pi", "Ei"), 1)}}


def amount(value, factor=1):
    """A Kubernetes quantity as an integer number of 1/factor units; ValueError when it is not a plain quantity."""
    match = QUANTITY.fullmatch(value) if isinstance(value, str) else None
    if match is None:
        raise ValueError("Invalid quantity.")
    result = int(Decimal(match[1]) * SCALE[match[2]] * factor)
    if result > MAX_AMOUNT:
        raise ValueError("Implausible quantity.")
    return result


def measured(usage):
    """(CPU in nanocores, memory in bytes). Both must be reported."""
    usage = object_data(usage)
    return amount(usage.get("cpu"), 10 ** 9), amount(usage.get("memory"))


def quantities(cpu, memory):
    return {"cpu": f"{cpu}n", "memory": f"{memory // 1024}Ki" if memory % 1024 == 0 else str(memory)}


def window_seconds(value):
    match = WINDOW.fullmatch(value) if isinstance(value, str) else None
    if match is None:
        raise ValueError("Invalid window.")
    hours, minutes, seconds = (Decimal(part or 0) for part in match.groups())
    return hours * 3600 + minutes * 60 + seconds


def sample(resource):
    """(timestamp, (window length, window)) of one NodeMetrics or PodMetrics object."""
    timestamp, window = resource.get("timestamp"), resource.get("window")
    if not isinstance(timestamp, str) or not TIMESTAMP.fullmatch(timestamp):
        raise ValueError("Invalid timestamp.")
    return timestamp, (window_seconds(window), window)


def listed(client, path, deadline, clock):
    remaining = deadline - clock()
    if remaining <= 0:
        raise TimeoutError("The usage deadline expired.")
    items = client.list_metrics(path, timeout=remaining, max_bytes=MAX_BYTES).get("items")
    if not isinstance(items, list):
        raise ValueError("Incompatible list response.")
    return [item for item in items if isinstance(item, dict)]


def node_usage(items, samples):
    nodes = {}
    for item in items:
        name = object_data(item.get("metadata")).get("name")
        if not dns_name(name):
            continue
        try:
            taken, usage = sample(item), measured(item.get("usage"))
        except ValueError:
            continue
        samples.append(taken)
        nodes[name] = quantities(*usage)
    return nodes


def namespace_usage(items, samples):
    totals, incomplete = {}, set()
    for item in items:
        namespace = object_data(item.get("metadata")).get("namespace")
        if not isinstance(namespace, str) or not DNS_LABEL.fullmatch(namespace):
            continue
        try:
            taken, containers = sample(item), item.get("containers")
            if not isinstance(containers, list) or not containers:
                raise ValueError("Incompatible container usage.")
            used = [measured(object_data(container).get("usage")) for container in containers]
        except ValueError:
            # A sum without this Pod would understate the namespace: report no value for it instead.
            incomplete.add(namespace)
            continue
        samples.append(taken)
        cpu, memory = totals.get(namespace, (0, 0))
        totals[namespace] = cpu + sum(value[0] for value in used), memory + sum(value[1] for value in used)
    return [{"namespace": name, **quantities(*totals[name])} for name in sorted(totals) if name not in incomplete]


def collect(client, *, clock=monotonic, deadline_seconds=DEADLINE_SECONDS):
    """Return (usage, {node name: quantities}). Both lists must succeed; any failure yields a status and no values."""
    deadline = clock() + deadline_seconds
    try:
        samples = []
        nodes = node_usage(listed(client, NODES_PATH, deadline, clock), samples)
        namespaces = namespace_usage(listed(client, PODS_PATH, deadline, clock), samples)
        if not nodes:
            # metrics-server answers with an empty list until its first scrape: nothing was measured yet.
            raise ValueError("No node usage was reported.")
    except HTTPError as error:
        code = error.code
        error.close()
        return {"status": "forbidden" if code in (401, 403) else "unavailable", "source": SOURCE}, {}
    except Exception:
        # Usage is optional: no failure of it may reach the inventory.
        return {"status": "unavailable", "source": SOURCE}, {}
    # The oldest sample and the longest window: the values are never presented as newer or sharper than they are.
    return {"status": "observed", "source": SOURCE, "observedAt": min(taken for taken, _ in samples),
            "window": max(window for _, window in samples)[1], "truncated": len(namespaces) > NAMESPACES,
            "byNamespace": namespaces[:NAMESPACES]}, nodes


def attach(inventory, client, **options):
    """Add `usage` to the inventory and `usage` (or null) to every listed node."""
    usage, nodes = collect(client, **options)
    inventory["usage"] = usage
    for node in inventory["kinds"]["nodes"].get("items", []):
        node["usage"] = nodes.get(node["name"])
