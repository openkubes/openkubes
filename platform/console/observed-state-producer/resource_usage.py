"""Current CPU and memory usage from the Kubernetes Metrics API (metrics-server), an optional part of the resource inventory.

One NodeMetrics and one PodMetrics LIST. Pod usage is summed per namespace here: no Pod or container name, label or
per-Pod value leaves the cluster. A value that metrics-server does not report stays absent: it is never 0 and never estimated.
"""

import copy
from datetime import datetime, timedelta, timezone
from fractions import Fraction
import json
import re
from threading import Event, Thread
from time import monotonic
from urllib.error import HTTPError

from workload_inventory import DNS_LABEL, dns_name, object_data

SOURCE = "metrics-server"
NODES_PATH = "/apis/metrics.k8s.io/v1beta1/nodes"
PODS_PATH = "/apis/metrics.k8s.io/v1beta1/pods"
API_VERSION = "metrics.k8s.io/v1beta1"
LIST_KINDS = {NODES_PATH: "NodeMetricsList", PODS_PATH: "PodMetricsList"}
# Own wall-clock budget, spent only after the inventory kinds were collected: a slow metrics-server never costs a kind. The
# reading thread checks it between steps (a blocked socket may outlive it); the queries never wait longer than this.
DEADLINE_SECONDS = 1.0
# metrics-server ignores `limit` and never pages, so the response size is the only read bound.
MAX_BYTES = 4 * 1024 * 1024
NAMESPACES = 500
# `usage` stays within 40,000 bytes; its other fields take less than 150.
MAX_COLUMN_BYTES = 40_000 - 150
MAX_CORES = 10 ** 9
MAX_MEMORY_BYTES = 10 ** 18
# The clock skew that the producer and the Console already accept for other observations.
MAX_FUTURE_SKEW = timedelta(seconds=60)

TIMESTAMP = re.compile(r"(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(?:\.(\d{1,9}))?Z", re.ASCII)
WINDOW = re.compile(r"(?=\d)(?:(\d{1,3})h)?(?:(\d{1,2})m)?(?:(\d{1,2}(?:\.\d{1,9})?)s)?", re.ASCII)
QUANTITY = re.compile(r"(\d{1,20})(?:\.(\d{1,9}))?(n|u|m|k|M|G|T|P|E|Ki|Mi|Gi|Ti|Pi|Ei)?", re.ASCII)
# Amounts are integers in units of 10^-18, the finest a quantity above can say (nine decimals of a nano): sums stay exact.
UNIT = 10 ** 18
SCALE = {None: UNIT, "n": UNIT // 10 ** 9, "u": UNIT // 10 ** 6, "m": UNIT // 1000,
         **{unit: UNIT * 1000 ** power for power, unit in enumerate(("k", "M", "G", "T", "P", "E"), 1)},
         **{unit: UNIT * 1024 ** power for power, unit in enumerate(("Ki", "Mi", "Gi", "Ti", "Pi", "Ei"), 1)}}


def amount(value, most):
    """A Kubernetes quantity in units of 10^-18, exact."""
    match = QUANTITY.fullmatch(value) if isinstance(value, str) else None
    if match is None:
        raise ValueError("Invalid quantity.")
    result = int(match[1] + (match[2] or "").ljust(9, "0")) * SCALE[match[3]] // 10 ** 9
    if result > most * UNIT:
        raise ValueError("Implausible quantity.")
    return result


def measured(usage):
    """(cores, bytes of memory) as exact amounts. Both must be reported."""
    usage = object_data(usage)
    return amount(usage.get("cpu"), MAX_CORES), amount(usage.get("memory"), MAX_MEMORY_BYTES)


def rounded(cpu, memory):
    """(millicores, MiB). The only rounding, and upwards: only a measured zero is 0."""
    return -(-cpu // SCALE["m"]), -(-memory // SCALE["Mi"])


def quantities(cpu, memory):
    return dict(zip(("cpuMillicores", "memoryMiB"), rounded(cpu, memory)))


def window_seconds(value):
    match = WINDOW.fullmatch(value) if isinstance(value, str) else None
    if match is None:
        raise ValueError("Invalid window.")
    hours, minutes, seconds = (Fraction(part or 0) for part in match.groups())
    length = hours * 3600 + minutes * 60 + seconds
    if not length:
        raise ValueError("Nothing was sampled.")
    return length


def instant(value):
    """A sortable UTC time; ValueError for a date or time that does not exist. "10:00:00.5Z" sorts before "10:00:00Z" as text."""
    match = TIMESTAMP.fullmatch(value) if isinstance(value, str) else None
    if match is None:
        raise ValueError("Invalid timestamp.")
    return datetime.fromisoformat(match[1]), match[2] or ""


def sample(resource, latest):
    """((time, timestamp), (window length, window)) of one NodeMetrics or PodMetrics object. A sample after `latest` is not
    a measurement: only the oldest time is reported, so nothing else would reveal it."""
    timestamp, window = resource.get("timestamp"), resource.get("window")
    taken = instant(timestamp)
    if taken > latest:
        raise ValueError("The sample is in the future.")
    return (taken, timestamp), (window_seconds(window), window)


def listed(client, path, deadline, clock):
    listing = client.list_metrics(path, timeout=remaining(deadline, clock), max_bytes=MAX_BYTES)
    remaining(deadline, clock)
    items = listing.get("items")
    if (listing.get("apiVersion"), listing.get("kind")) != (API_VERSION, LIST_KINDS[path]) or not isinstance(items, list):
        raise ValueError("Incompatible list response.")
    if object_data(listing.get("metadata")).get("continue") not in (None, ""):
        raise ValueError("Incomplete list response.")
    return items


def remaining(deadline, clock):
    left = deadline - clock()
    if left <= 0:
        raise TimeoutError("The usage deadline expired.")
    return left


def node_usage(items, latest):
    """{node name: (sample, (cpu, memory))}. A node that is unreadable or reported twice has no value."""
    nodes, seen = {}, set()
    for item in items:
        name = object_data(item.get("metadata")).get("name")
        if not dns_name(name):
            continue
        if name in seen:
            nodes.pop(name, None)
            continue
        seen.add(name)
        try:
            nodes[name] = sample(item, latest), measured(item.get("usage"))
        except ValueError:
            continue
    return nodes


def namespace_usage(items, latest):
    """({namespace: [(sample, (cpu, memory)) per Pod]}, {(namespace, Pod name)}). A namespace with an unreadable or repeated
    Pod is left out: a sum without it, or with it counted twice, would be wrong."""
    namespaces, unreadable, seen = {}, set(), set()
    for item in items:
        metadata = object_data(item.get("metadata"))
        namespace, name = metadata.get("namespace"), metadata.get("name")
        if not isinstance(namespace, str) or not DNS_LABEL.fullmatch(namespace):
            raise ValueError("Pod usage without a namespace.")
        try:
            containers = item.get("containers")
            if not dns_name(name) or (namespace, name) in seen or not isinstance(containers, list) or not containers:
                raise ValueError("Incompatible Pod usage.")
            seen.add((namespace, name))
            names = [object_data(container).get("name") for container in containers]
            if not all(isinstance(name, str) and DNS_LABEL.fullmatch(name) for name in names) or len(set(names)) < len(names):
                raise ValueError("Unnamed or repeated container.")
            used = [measured(container.get("usage")) for container in containers]
            namespaces.setdefault(namespace, []).append(
                (sample(item, latest), (sum(cpu for cpu, _ in used), sum(memory for _, memory in used))))
        except ValueError:
            unreadable.add(namespace)
    return {name: pods for name, pods in namespaces.items() if name not in unreadable}, seen


def running_pods(inventory):
    """{(namespace, name)} of the listed Pods with a running container, or None when the Pod list is not complete."""
    pods = inventory["kinds"]["pods"]
    if pods["status"] != "observed" or pods["truncated"]:
        return None
    return {(item["namespace"], item["name"]) for item in pods["items"]
            if any(container["state"] == "running" for container in item["containers"])}


def partial_mask(flags):
    """One bit per namespace, four per lowercase hex character, highest bit first and padded with zeros; "" when none is set."""
    if not any(flags):
        return ""
    bits = "".join("1" if flag else "0" for flag in flags)
    width = -(-len(bits) // 4)
    return f"{int(bits.ljust(width * 4, '0'), 2):0{width}x}"


def columns(names, values, short):
    """Columns, because repeated keys would cost more than the values: index i is one namespace. The last namespaces are
    dropped until the columns fit."""
    count = len(values)
    while True:
        rows = names[:count]
        result = {"truncated": count < len(names), "namespaces": rows, "cpuMillicores": [cpu for cpu, _ in values[:count]],
                  "memoryMiB": [memory for _, memory in values[:count]], "partial": partial_mask([name in short for name in rows])}
        excess = len(json.dumps(result, separators=(",", ":"))) - MAX_COLUMN_BYTES
        if excess <= 0:
            return result
        # Dropping r rows saves at most 106 * r + 126 bytes (the mask can disappear with them), less than 120 * (r + 1):
        # this never drops one too many.
        count -= max(1, excess // 120)


def collect(client, running, now, deadline, *, clock=monotonic):
    """Return (usage, {node name: quantities}). Both lists must succeed; any failure yields a status and no values.
    `running` is the result of running_pods()."""
    try:
        node_items, pod_items = (listed(client, path, deadline, clock) for path in (NODES_PATH, PODS_PATH))
        limit = now().astimezone(timezone.utc).replace(tzinfo=None) + MAX_FUTURE_SKEW
        latest = limit.replace(microsecond=0), f"{limit.microsecond:06d}000"
        nodes = node_usage(node_items, latest)
        namespaces, reported = namespace_usage(pod_items, latest)
        if not nodes:
            # metrics-server answers with an empty list until its first scrape: nothing was measured yet.
            raise ValueError("No node usage was reported.")
        short = {namespace for namespace, _ in (running or set()) - reported}
        names = sorted(namespaces)
        samples = [taken for taken, _ in nodes.values()] + [taken for pods in namespaces.values() for taken, _ in pods]
        # The oldest sample and the longest window: the values are never presented as newer or sharper than they are.
        usage = {"status": "observed", "source": SOURCE, "observedAt": min(taken for taken, _ in samples)[1],
                 "window": max(window for _, window in samples)[1], "coverageChecked": running is not None,
                 **columns(names, [rounded(*map(sum, zip(*(used for _, used in namespaces[name])))) for name in names[:NAMESPACES]],
                           short)}
        node_quantities = {name: quantities(*used) for name, (_, used) in nodes.items()}
        remaining(deadline, clock)
        return usage, node_quantities
    except HTTPError as error:
        code = error.code
        error.close()
        return unreported("forbidden" if code in (401, 403) else "unavailable")
    except Exception:
        # Usage is optional: no failure of it may reach the inventory.
        return unreported("unavailable")


def unreported(status):
    return {"status": status, "source": SOURCE}, {}


class Reading:
    """One usage collection that several queries may use. Each waits only as long as its own time allows."""

    def __init__(self, deadline):
        self.deadline, self.done = deadline, Event()
        self.result = unreported("unavailable")

    def finish(self, result):
        # Checked again here: the thread may have been paused after its own last check.
        self.result = result if monotonic() <= self.deadline else unreported("unavailable")
        self.done.set()

    def wait(self, finish_by):
        """The result if it is there, or arrives before both deadlines; otherwise usage is unavailable for this query."""
        left = min(self.deadline, finish_by) - monotonic()
        return copy.deepcopy(self.result) if self.done.wait(max(0, left)) else unreported("unavailable")


class Collector:
    """Reads usage in a background thread, one at a time, so that nothing metrics-server or the connection does can hold the
    inventory. Called only by the query that refreshes the inventory, under its lock: it never waits."""

    def __init__(self, client, now):
        self.client, self.now = client, now
        self.task = None

    def start(self, inventory):
        reading = Reading(monotonic() + DEADLINE_SECONDS)
        if self.task is not None and self.task.is_alive():
            # No second read beside a stuck one.
            reading.finish(unreported("unavailable"))
            return reading
        try:
            running = running_pods(inventory)
            self.task = Thread(target=lambda: reading.finish(collect(self.client, running, self.now, reading.deadline)),
                               name="producer-usage", daemon=True)
            self.task.start()
        except Exception:
            # Such as no thread available. Usage is optional, the inventory is not.
            reading.finish(unreported("unavailable"))
        return reading


def attach(snapshot, usage, nodes, budget, serialized_size):
    """Add usage to an inventory that was already fitted to the budget. Usage only takes the space that is left: when it
    does not fit it is unavailable (the nodes say null, or nothing when that is too long), and when even the status does not
    fit it is absent. No inventory row is ever dropped for it."""
    inventory = snapshot["data"].get("resourceInventory")
    if not inventory:
        return
    rows = object_data(inventory["kinds"].get("nodes")).get("items", [])
    for entry, values in ((usage, nodes), unreported("unavailable")):
        inventory["usage"] = entry
        for row in rows:
            row["usage"] = values.get(row["name"])
        if serialized_size(snapshot) <= budget:
            return
    for row in rows:
        del row["usage"]
    if serialized_size(snapshot) > budget:
        del inventory["usage"]
