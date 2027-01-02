from datetime import datetime, timedelta, timezone
from fractions import Fraction
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import tempfile
from threading import Event, Thread, current_thread
from time import monotonic, sleep
import unittest
from unittest.mock import Mock, patch
from urllib.request import urlopen

import resource_inventory
import resource_usage
from app import KubernetesApiClient, ObservedStateProducer, ProducerConfig, read_until, serialized_size
from test_app import hosting_observation
from test_ownership import tenant_map
from test_resource_inventory import SECRET, TS, FakeClient, full_cluster, http_error, meta, pod

NODES, PODS = resource_usage.NODES_PATH, resource_usage.PODS_PATH
HEAD = {NODES: {"kind": "NodeMetricsList", "apiVersion": "metrics.k8s.io/v1beta1"},
        PODS: {"kind": "PodMetricsList", "apiVersion": "metrics.k8s.io/v1beta1"}}
OLD, NEW = "2026-12-25T09:59:30Z", "2026-12-25T09:59:45Z"


def metric(name, namespace=None, timestamp=NEW, window="15.5s", **fields):
    return {"metadata": {"name": name, "labels": {"token": SECRET}, **({"namespace": namespace} if namespace else {})},
            "timestamp": timestamp, "window": window, **fields}


def node_metric(name, cpu="250m", memory="1Gi", **fields):
    return metric(name, usage={"cpu": cpu, "memory": memory}, **fields)


def pod_metric(name, namespace, *usage, **fields):
    return metric(name, namespace, containers=[{"name": f"{SECRET}-{i}", "usage": {"cpu": cpu, "memory": memory}}
                                               for i, (cpu, memory) in enumerate(usage)],
                  **fields)


class MetricsClient(FakeClient):
    """The inventory fixture plus a metrics-server that, like the real one, returns everything in one response."""

    def __init__(self, items=None, metrics=None, errors=None):
        super().__init__(full_cluster() if items is None else items)
        self.metrics = {NODES: [node_metric("node-a")], PODS: [pod_metric("web", "demo", ("1m", "1Ki"))]} | (metrics or {})
        self.metric_errors, self.options = errors or {}, []

    def list_metrics(self, path, *, timeout, max_bytes):
        self.calls.append((path, None, None))
        self.options.append((timeout, max_bytes))
        if path in self.metric_errors:
            raise self.metric_errors[path]
        return {**HEAD[path], "metadata": {}, "items": self.metrics[path]}


class StuckClient(MetricsClient):
    """A metrics-server that answers only when released, whatever timeout it is given."""

    def __init__(self):
        super().__init__()
        self.release, self.reached, self.asked = Event(), Event(), []

    def list_metrics(self, path, **options):
        self.asked.append(path)
        self.reached.set()
        self.release.wait(20)
        return super().list_metrics(path, **options)


COLUMNS = ("namespaces", "cpuMillicores", "memoryMiB", "partial")


def running_in(client):
    return resource_usage.running_pods(resource_inventory.observe(client, "cluster-x", TS))


def usage_of(**options):
    """Collect as the producer does: the inventory first, then usage."""
    client = MetricsClient(**options)
    return resource_usage.collect(client, running_in(client), now, monotonic() + 1)


def observed(client, budget=10 ** 9):
    inventory = resource_inventory.observe(client, "cluster-x", TS)
    snapshot = {"data": {"resourceInventory": inventory}}
    resource_usage.attach(snapshot, *resource_usage.collect(client, resource_usage.running_pods(inventory), now, monotonic() + 1), budget, serialized_size)
    return inventory


def ticking(*times):
    ticks = iter(times)
    return lambda: next(ticks)


def now():
    return datetime(2026, 12, 25, 10, 0, tzinfo=timezone.utc)


UNAVAILABLE = {"status": "unavailable", "source": "metrics-server"}


def producer_for(directory, fake, **options):
    client = Mock()
    client.read_hosting_cluster.return_value = hosting_observation()
    client.list_resource_page.side_effect, client.list_metrics.side_effect = fake.list_resource_page, fake.list_metrics
    owners = tenant_map(directory, {"management/ok-mgmt": "platform", "hosting/ok-shared": "team-a"})
    return ObservedStateProducer(client, ProducerConfig(source_mode="hosting-cluster", resource_inventory=True,
                                                        ownership_file=owners, **options), now=now)


class ResourceUsageTests(unittest.TestCase):
    def test_usage_is_summed_per_namespace_and_attached_to_nodes(self):
        nodes = [{"metadata": meta(name, f"{name}-uid")} for name in ("node-a", "node-b")]
        client = MetricsClient({"/api/v1/nodes": nodes}, {
            NODES: [node_metric("node-a", "86319344n", "1961792Ki", window="10s")],
            PODS: [pod_metric("web-1", "demo", ("672830n", "25Mi"), ("1m", "512")),
                   pod_metric("web-2", "demo", ("2u", "1Ki"), timestamp=OLD, window="1m0s"),
                   pod_metric("dns", "kube-system", ("0", "18728Ki"))]})
        inventory = observed(client)
        self.assertEqual(inventory["usage"], {
            "status": "observed", "source": "metrics-server", "observedAt": OLD, "window": "1m0s", "truncated": False, "coverageChecked": True,
            # 1.67483 m and 25 MiB + 1536 bytes; 0 and 18.29 MiB. Rounded up after adding, not per container.
            "namespaces": ["demo", "kube-system"], "cpuMillicores": [2, 0], "memoryMiB": [26, 19], "partial": ""})
        self.assertEqual([item["usage"] for item in inventory["kinds"]["nodes"]["items"]],
                         [{"cpuMillicores": 87, "memoryMiB": 1916}, None], "an unreported node is null, never 0")
        body = json.dumps(inventory)
        for leaked in (SECRET, "web-1", "web-2", "dns", "containers"):
            self.assertNotIn(leaked, body)

    def test_no_failure_changes_the_inventory(self):
        plain = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)
        cases = [(http_error(code), status) for code, status in
                 ((401, "forbidden"), (403, "forbidden"), (404, "unavailable"), (500, "unavailable"), (503, "unavailable"))]
        cases += [(error, "unavailable") for error in
                  (TimeoutError(), RuntimeError("over the response limit"), ValueError(), KeyError("x"), Exception("IncompleteRead"))]
        for path in (NODES, PODS):
            for error, status in cases:
                with self.subTest(path=path, error=repr(error)):
                    inventory = observed(MetricsClient(errors={path: error}))
                    self.assertEqual(inventory.pop("usage"), {"status": status, "source": "metrics-server"})
                    self.assertEqual([item.pop("usage") for item in inventory["kinds"]["nodes"]["items"]], [None])
                    self.assertEqual(inventory, plain)

    def test_a_forbidden_node_kind_still_allows_usage(self):
        client = MetricsClient()
        client.errors = {"/api/v1/nodes": http_error(403)}
        inventory = observed(client)
        self.assertEqual(inventory["kinds"]["nodes"], {"status": "forbidden", "truncated": False})
        self.assertEqual(inventory["usage"]["status"], "observed")

    def test_incompatible_lists_are_unavailable(self):
        for path, good in ((NODES, node_metric("node-a")), (PODS, pod_metric("p", "demo", ("1m", "1Ki")))):
            head = HEAD[path]
            for listing in ({}, head, {**head, "items": None}, {**head, "items": {}}, {**head, "items": "x"},
                            {**head, "items": [good, "x"]}, {**head, "items": [None, good]}, {"items": [good]},
                            {**head, "items": [good], "kind": "PodList"}, {**head, "items": [good], "apiVersion": "v1"},
                            *({**head, "items": [good], "metadata": {"continue": token}} for token in ("more", False, 0, {}))):
                with self.subTest(path=path, listing=listing):
                    client = MetricsClient()
                    original = client.list_metrics
                    client.list_metrics = lambda asked, **options: listing if asked == path else original(asked, **options)
                    self.assertEqual(observed(client)["usage"], UNAVAILABLE)
        for items in ([], [node_metric("node-a", cpu=None)], [node_metric("Not A Node")]):
            with self.subTest(nodes=items):
                self.assertEqual(usage_of(metrics={NODES: items})[0], UNAVAILABLE, "nothing measured is not observed")
        for namespace in (None, "Not_Valid"):
            self.assertEqual(usage_of(metrics={PODS: [pod_metric("p", namespace, ("1m", "1Ki"))]})[0], UNAVAILABLE)

    def test_invalid_node_samples_are_absent(self):
        broken = {"cpu": {"cpu": "-1"}, "no-memory": {"memory": None}, "number": {"cpu": 1}, "exponent": {"cpu": "1e3"},
                  "unit": {"memory": "1Xi"}, "huge": {"memory": "99999999999999999999Ei"}, "stamp": {"timestamp": "yesterday"}, "impossible": {"timestamp": "2026-02-30T10:00:00Z"},
                  "digits": {"cpu": "\u0661"},
                  "no-stamp": {"timestamp": None}, "window": {"window": ""}, "zero": {"window": "0s"}, "zeros": {"window": "0m0s"}, "no-window": {"window": None}}
        usage, nodes = usage_of(metrics={NODES: [node_metric("good"), *(node_metric(name, **fields) for name, fields in broken.items())]})
        self.assertEqual((usage["status"], list(nodes)), ("observed", ["good"]))

    def test_a_namespace_with_an_unreadable_pod_is_left_out(self):
        good = pod_metric("good", "demo", ("1m", "1Ki"))
        for bad in (pod_metric("bad", "demo", ("1m", "1Ki"), (None, "1Ki")), pod_metric("bad", "demo", ("1m", "x")),
                    pod_metric("bad", "demo"), metric("bad", "demo"), metric("bad", "demo", containers=["x"]), metric("bad", "demo", containers=5),
                    *(metric("bad", "demo", containers=[{"name": name, "usage": {"cpu": "1m", "memory": "1Ki"}} for name in names])
                      for names in (("same", "same"), (None,), ("Not A Name",), (["x"],), ("worker.sidecar",), ("x" * 64,))),
                    pod_metric("bad", "demo", ("1m", "1Ki"), timestamp="x"), pod_metric(None, "demo", ("1m", "1Ki")),
                    pod_metric("good", "demo", ("1m", "1Ki"))):
            for pods in ([good, bad], [bad, good]):
                with self.subTest(pods=pods):
                    usage, _ = usage_of(metrics={PODS: [*pods, pod_metric("other", "other", ("1m", "1Ki"))]})
                    self.assertEqual(usage["namespaces"], ["other"])

    def test_a_node_reported_twice_has_no_value(self):
        for items in ([node_metric("twice"), node_metric("twice", cpu="1"), node_metric("twice")],
                      [node_metric("twice", cpu=None), node_metric("twice")]):
            usage, nodes = usage_of(metrics={NODES: [*items, node_metric("once")]})
            self.assertEqual((usage["status"], list(nodes)), ("observed", ["once"]))

    def test_running_pods_without_usage_mark_their_namespace(self):
        pods = [pod("web", "demo"), pod("new", "demo"), pod("crashed", "other"), pod("ok", "other"), pod("gone", "silent")]
        for item in pods:
            item["status"]["containerStatuses"][0]["state"] = {"running": {}}
        pods[2]["status"]["containerStatuses"][0]["state"] = {"waiting": {"reason": "CrashLoopBackOff"}}
        metrics = {PODS: [pod_metric("web", "demo", ("1m", "1Ki")), pod_metric("ok", "other", ("1m", "1Ki"))]}
        usage, _ = usage_of(items={"/api/v1/pods": pods}, metrics=metrics)
        self.assertTrue(usage["coverageChecked"])
        self.assertEqual([usage[key] for key in COLUMNS], [["demo", "other"], [1, 1], [1, 1], "8"])
        reverse = {PODS: [pod_metric("web", "demo", ("1m", "1Ki")), pod_metric("new", "demo", ("1m", "1Ki"))]}
        reverse[PODS].append(pod_metric("else", "other", ("1m", "1Ki")))
        self.assertEqual(usage_of(items={"/api/v1/pods": pods}, metrics=reverse)[0]["partial"], "4", "the second bit, not the order found")
        many = {"/api/v1/pods": [pod(f"p-{i:04d}") for i in range(501)]}
        for options in ({"items": many}, {"items": {}, "forbid": True}):
            client = MetricsClient(options["items"], metrics)
            if options.get("forbid"):
                client.errors = {"/api/v1/pods": http_error(403)}
            usage = observed(client)["usage"]
            self.assertEqual((usage["status"], usage["coverageChecked"]), ("observed", False))
            self.assertEqual(usage["partial"], "")

    def test_samples_are_compared_as_times(self):
        for stamps, oldest in (((TS, "2026-12-25T10:00:00.500Z"), TS), (("2026-12-25T10:00:00.5Z", "2026-12-25T10:00:00.25Z"), "2026-12-25T10:00:00.25Z"),
                               (("2020-01-01T00:00:00Z", TS), "2020-01-01T00:00:00Z")):
            for first, second in (stamps, stamps[::-1]):
                usage, _ = usage_of(metrics={NODES: [node_metric("node-a", timestamp=first)],
                                             PODS: [pod_metric("p", "demo", ("1m", "1Ki"), timestamp=second)]})
                self.assertEqual(usage["observedAt"], oldest, "reported as measured; the Console decides what is stale")

    def test_namespaces_are_bounded_and_marked(self):
        for count, truncated in ((500, False), (501, True)):
            usage, _ = usage_of(metrics={PODS: [pod_metric("p", f"ns-{i:04d}", ("1m", "1Ki")) for i in reversed(range(count))]})
            self.assertEqual(([len(usage[key]) for key in COLUMNS], usage["truncated"]), ([500, 500, 500, 0], truncated))
            self.assertEqual(usage["namespaces"], [f"ns-{i:04d}" for i in range(500)])
        client = MetricsClient(metrics={PODS: [pod_metric("p", f"ns-{i:04d}", ("1m", "1Ki")) for i in range(501)]})
        usage, _ = resource_usage.collect(client, {("ns-0499", "missing"), ("ns-0500", "missing")}, now, monotonic() + 1)
        self.assertEqual((usage["partial"], usage["truncated"]), ("0" * 124 + "1", True), "never a bit outside the columns")
        self.assertEqual(len(usage["namespaces"]), 500)

    def test_future_samples_are_unreadable(self):
        for stamp, readable in (("2026-12-25T10:01:00Z", True), ("2026-12-25T10:01:00.000000000Z", True), ("2026-12-25T10:01:00.000000001Z", False),
                                ("2026-12-25T10:01:01Z", False), ("2099-01-01T00:00:00Z", False)):
            usage, nodes = usage_of(metrics={
                NODES: [node_metric("node-a"), node_metric("ahead", timestamp=stamp)],
                PODS: [pod_metric("p", "demo", ("1m", "1Ki")), pod_metric("p", "ahead", ("1m", "1Ki"), timestamp=stamp)]})
            self.assertEqual((usage["status"], usage["observedAt"]), ("observed", NEW))
            self.assertEqual(("ahead" in nodes, "ahead" in usage["namespaces"]), (readable,) * 2, stamp)
        self.assertEqual(usage_of(metrics={NODES: [node_metric("node-a", timestamp="2099-01-01T00:00:00Z")]})[0], UNAVAILABLE)
        client = MetricsClient()
        usage, _ = resource_usage.collect(client, running_in(client), lambda: now().astimezone(timezone(timedelta(hours=-5))),
                                          monotonic() + 1)
        self.assertEqual(usage["status"], "observed", "the clock's own time zone does not matter")

    def test_usage_runs_last_with_its_own_shared_budget(self):
        client = MetricsClient()
        observed(client)
        self.assertEqual([call[0] for call in client.calls[-2:]], [NODES, PODS])
        self.assertEqual(len(client.calls), 21)
        for timeout, max_bytes in client.options:
            self.assertTrue(0 < timeout <= 1.0)
            self.assertEqual(max_bytes, 4 * 1024 * 1024)
        # Clock reads: before and after the node list, before and after the Pod list, after the aggregation.
        running = running_in(FakeClient(full_cluster()))
        for times, status, timeouts in (((0, 0.5, 0.75, 0.8, 0.9), "observed", [1.0, 0.25]), ((0, 1.0), "unavailable", [1.0]),
                                        ((0, 0.5, 1.0), "unavailable", [1.0]), ((0, 0.5, 0.75, 5.9), "unavailable", [1.0, 0.25]),
                                        ((0, 0.5, 0.75, 0.9, 1.0), "unavailable", [1.0, 0.25])):
            client = MetricsClient()
            usage, nodes = resource_usage.collect(client, running, now, 1.0, clock=ticking(*times))
            self.assertEqual((usage["status"], bool(nodes), [timeout for timeout, _ in client.options]),
                             (status, status == "observed", timeouts), times)
        events, quantities = [], resource_usage.rounded
        with patch("resource_usage.rounded", side_effect=lambda *used: events.append("work") or quantities(*used)):
            resource_usage.collect(MetricsClient(), running, now, 1.0, clock=lambda: events.append("clock") or 0)
        self.assertEqual((events.count("work"), events[-1]), (2, "clock"), "the last check covers all the work")

    def test_quantities_are_exact(self):
        for value, expected in (("1", "1"), ("250m", "0.25"), ("1.5", "1.5"), ("7u", "0.000007"), ("9n", "0.000000009"), ("0", "0"),
                                ("0.000000001n", "0.000000000000000001"), ("1k", "1000"), ("2G", "2000000000"), ("3Ki", "3072"),
                                ("1.5Gi", "1610612736"), ("2Ti", str(2 * 1024 ** 4)), ("0.000000001Ki", "0.000001024")):
            self.assertEqual(Fraction(resource_usage.amount(value, 10 ** 18), 10 ** 18), Fraction(expected), value)
        for cpu, memory, valid in ((str(10 ** 9), str(10 ** 18), True), (f"{10 ** 9}.000000001", "1", False), ("1", str(10 ** 18 + 1), False)):
            _, nodes = usage_of(metrics={NODES: [node_metric("good"), node_metric("big", cpu, memory)]})
            self.assertEqual("big" in nodes, valid, (cpu, memory))
        for value, seconds in (("15.683s", "15.683"), ("1m0s", "60"), ("1h2m3s", "3723"), ("2m", "120")):
            self.assertEqual(resource_usage.window_seconds(value), Fraction(seconds))

    def test_request_has_no_query_and_keeps_its_bounds(self):
        client = Mock(spec=KubernetesApiClient)
        with patch("app.monotonic", return_value=100.0):
            KubernetesApiClient.list_metrics(client, PODS, timeout=0.5, max_bytes=10)
        client._get_json.assert_called_once_with("/apis/metrics.k8s.io/v1beta1/pods", timeout=0.5, max_bytes=10, deadline=100.5)

    def test_a_bounded_read_never_exceeds_its_limit(self):
        endless = Mock(read1=lambda size: b"x" * size)
        self.assertEqual(len(read_until(endless, 100_000, float("inf"))), 100_000)

    def test_a_trickling_response_stops_at_the_deadline(self):
        class Handler(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def do_GET(self):  # noqa: N802
                body = json.dumps({"items": ["x" * 200_000]}).encode()
                self.send_response(200)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                pieces = 20 if self.path == "/slow" else 2
                size = len(body) // pieces + 1
                for start in range(0, len(body), size):
                    try:
                        self.wfile.write(body[start:start + size])
                    except OSError:
                        return
                    sleep(0.1 if self.path == "/slow" else 0)

            def log_message(self, *_args):
                pass

        with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server, tempfile.NamedTemporaryFile("w") as token:
            Thread(target=server.serve_forever, daemon=True).start()
            token.write("token")
            token.flush()
            client = KubernetesApiClient("127.0.0.1", 1, token_file=token.name, ca_file=None,
                                         opener=lambda request, context, timeout: urlopen(request, timeout=timeout))
            client.base_url = f"http://127.0.0.1:{server.server_port}"
            self.assertEqual(len(client.list_metrics("/fast", timeout=5, max_bytes=10 ** 6)["items"][0]), 200_000)
            with self.assertRaises(RuntimeError):
                client.list_metrics("/fast", timeout=5, max_bytes=100_000)
            started = monotonic()
            with self.assertRaises(TimeoutError):
                client.list_metrics("/slow", timeout=0.3, max_bytes=10 ** 6)
            self.assertLess(monotonic() - started, 0.9, "every chunk arrives within the socket timeout, the whole does not")
            server.shutdown()

    def test_a_stuck_metrics_server_never_holds_a_query(self):
        client = StuckClient()
        self.addCleanup(client.release.set)
        inventory = resource_inventory.observe(client, "cluster-x", TS)
        before = json.dumps(inventory)
        collector = resource_usage.Collector(client, now)
        with patch("resource_usage.DEADLINE_SECONDS", 0.2):
            started = monotonic()
            reading = collector.start(inventory)
            self.assertLess(monotonic() - started, 0.1, "starting never waits")
            self.assertEqual(reading.wait(started + 60), (UNAVAILABLE, {}))
            self.assertTrue(0.15 < monotonic() - started < 1, "ignoring every timeout does not help metrics-server")
            started = monotonic()
            self.assertEqual(collector.start(inventory).wait(started + 60), (UNAVAILABLE, {}))
            self.assertLess(monotonic() - started, 0.1)
            self.assertEqual(len(client.asked), 1, "no second request beside a stuck one")
            client.release.set()
            collector.task.join(5)
            self.assertEqual(reading.wait(monotonic() + 60), (UNAVAILABLE, {}), "a late result is discarded for every query")
            self.assertEqual(json.dumps(inventory), before)
            self.assertEqual(collector.start(inventory).wait(monotonic() + 60)[0]["status"], "observed", "and the next read works")

    def test_overlapping_queries_wait_only_for_themselves(self):
        fake = StuckClient()
        self.addCleanup(fake.release.set)
        with tempfile.TemporaryDirectory() as directory, patch("resource_usage.DEADLINE_SECONDS", 3.0), \
                patch("app.RESOURCE_USAGE_FINISH_SECONDS", 0.5):
            producer = producer_for(directory, fake, resource_usage=True)
            early_read, results = Event(), {}

            def hosting(*_args):
                if current_thread().name == "early":
                    early_read.wait(5)
                return hosting_observation()
            producer.client.read_hosting_cluster.side_effect = hosting

            def query(name):
                inventory = producer.snapshot_v2(include_resource_inventory=True)["data"]["resourceInventory"]
                results[name] = monotonic(), inventory

            # "early" starts first but is slow before the inventory; "late" refreshes the inventory and meets a stuck usage read.
            early = Thread(target=query, args=("early",), name="early")
            early.start()
            sleep(0.6)
            late = Thread(target=query, args=("late",), name="late")
            late.start()
            self.assertTrue(fake.reached.wait(5))
            released = monotonic()
            early_read.set()
            early.join(5)
            self.assertLess(results["early"][0] - released, 0.25, "its own time is over: it takes the inventory and does not wait")
            self.assertNotIn("late", results, "the other query is still waiting for usage")
            late.join(5)
            self.assertLess(results["late"][0] - released, 1.5)
            for _, inventory in results.values():
                self.assertEqual(inventory["usage"], UNAVAILABLE)
                self.assertTrue(all(kind["status"] == "observed" for kind in inventory["kinds"].values()))
            self.assertEqual(len(fake.asked), 1)

    def test_queries_share_a_result_without_sharing_objects(self):
        client = MetricsClient()
        collector = resource_usage.Collector(client, now)
        reading = collector.start(resource_inventory.observe(client, "cluster-x", TS))
        first, second = reading.wait(monotonic() + 60), reading.wait(0)
        self.assertEqual(first[0]["status"], "observed")
        self.assertEqual(first, second, "a result that is there needs no waiting time")
        before = json.dumps(second)
        first[0]["namespaces"].clear()
        first[1].clear()
        self.assertEqual(json.dumps(second), before)
        self.assertEqual(json.dumps(reading.wait(0)), before)

    def test_only_a_finished_reading_counts(self):
        observed = {"status": "observed"}, {}
        reading = resource_usage.Reading(monotonic() + 60)
        reading.result = observed
        self.assertEqual(reading.wait(0), (UNAVAILABLE, {}))
        reading.finish(observed)
        self.assertEqual(reading.wait(0), observed)
        late = resource_usage.Reading(monotonic() - 0.01)
        late.finish(observed)
        self.assertEqual(late.wait(monotonic() + 60), (UNAVAILABLE, {}), "published after the deadline")

    def test_a_reading_has_one_second(self):
        client = MetricsClient()
        collector = resource_usage.Collector(client, now)
        collector.start(resource_inventory.observe(client, "cluster-x", TS)).wait(monotonic() + 60)
        self.assertTrue(0.7 < client.options[0][0] <= 1.0, client.options)

    def test_a_reading_that_cannot_start_is_unavailable(self):
        client = MetricsClient()
        inventory = resource_inventory.observe(client, "cluster-x", TS)
        collector = resource_usage.Collector(client, now)
        for broken, error in (("Thread.start", RuntimeError("can't start new thread")), ("running_pods", KeyError("x"))):
            with self.subTest(broken), patch(f"resource_usage.{broken}", side_effect=error):
                started = monotonic()
                self.assertEqual(collector.start(inventory).wait(started + 60), (UNAVAILABLE, {}))
                self.assertLess(monotonic() - started, 0.1)
        self.assertEqual(collector.start(inventory).wait(monotonic() + 60)[0]["status"], "observed")

    def test_the_wait_counts_from_the_start_of_the_query(self):
        clock = [100.0]
        with tempfile.TemporaryDirectory() as directory, patch("app.monotonic", lambda: clock[0]):
            producer = producer_for(directory, MetricsClient(), resource_usage=True)

            def slow_read(*_args):
                clock[0] += 2
                return hosting_observation()
            producer.client.read_hosting_cluster.side_effect = slow_read
            reading = Mock(wait=Mock(return_value=(UNAVAILABLE, {})))
            producer._usage = Mock(start=Mock(return_value=reading))
            producer.snapshot_v2(include_resource_inventory=True)
            reading.wait.assert_called_once_with(103.5)

    def test_rounding_never_hides_a_small_value(self):
        for cpu, memory, expected in (("0", "0", (0, 0)), ("1n", "1", (1, 1)), ("1m", "1Mi", (1, 1)), ("1000001n", "1048577", (2, 2)),
                                      ("64", "256Gi", (64_000, 262_144)), ("999999999999999n", "512Pi", (10 ** 9, 2 ** 39))):
            usage, nodes = usage_of(metrics={NODES: [node_metric("n", cpu, memory)], PODS: [pod_metric("p", "demo", (cpu, memory))]})
            self.assertEqual((usage["cpuMillicores"] + usage["memoryMiB"]), list(expected))
            self.assertEqual(nodes["n"], dict(zip(COLUMNS[1:3], expected)))
        # Fractions of a byte or nanocore are added exactly: together these are 1 m and 1 MiB, not a little more.
        parts = ("999999.5n", "1048575500m"), ("0.5n", "500m")
        for pods in ([pod_metric("p", "demo", *parts)], [pod_metric(f"p-{i}", "demo", part) for i, part in enumerate(parts)]):
            usage, _ = usage_of(metrics={PODS: pods})
            self.assertEqual((usage["cpuMillicores"], usage["memoryMiB"]), ([1], [1]))

    def test_the_size_for_500_namespaces(self):
        names = [f"{i:03d}{'n' * 60}" for i in range(500)]
        running = {(name, "missing") for name in names}
        sizes = {}
        # 250m and 1 GiB, or 64 cores and 256 GiB, in every namespace; the size is the compact JSON the producer sends.
        for label, used in (("typical", ("250m", "1Gi")), ("large", ("64", "256Gi"))):
            client = MetricsClient(metrics={PODS: [pod_metric("p", name, used) for name in names]})
            for coverage, pods in (("complete", set()), ("all partial", running)):
                usage, _ = resource_usage.collect(client, pods, now, monotonic() + 5)
                self.assertEqual((usage["partial"], usage["truncated"]), ("f" * 125 if pods else "", False))
                sizes[f"{label}, {coverage}"] = serialized_size(usage)
        print(f"\n500 namespaces with 63-character names, bytes: {sizes}")
        self.assertLessEqual(max(sizes.values()), 40_000)

    def test_the_last_namespaces_are_dropped_at_the_byte_cap(self):
        names = [f"{i:03d}{'n' * 60}" for i in range(500)]
        values = [(10 ** (i % 17), 10 ** (16 - i % 17)) for i in range(500)]
        size = lambda count, truncated: serialized_size({
            "truncated": truncated, "namespaces": names[:count], "cpuMillicores": [cpu for cpu, _ in values[:count]],
            "memoryMiB": [memory for _, memory in values[:count]], "partial": "f" * -(-count // 4)})
        for count in (500, 499, 498, 400, 7, 1, 0):
            for spare in (0, 1):
                # Exactly enough room for `count` namespaces, and one byte more; one byte less drops exactly one.
                with patch("resource_usage.MAX_COLUMN_BYTES", size(count, count < 500) + spare):
                    result = resource_usage.columns(names, values, set(names))
                self.assertEqual((len(result["namespaces"]), result["truncated"]), (count, count < 500))
                self.assertEqual({len(result[key]) for key in COLUMNS[:3]}, {count})
            if count:
                with patch("resource_usage.MAX_COLUMN_BYTES", size(count, count < 500) - 1):
                    result = resource_usage.columns(names, values, set(names))
                self.assertEqual((len(result["namespaces"]), result["truncated"]), (count - 1, True))
        # End to end with the real cap, the longest other fields and values no cluster has.
        pods = [pod_metric("p", name, ("100000", "100Ti"), timestamp="2026-12-25T10:00:00.123456789Z", window="100h59m59.123456789s")
                for name in names]
        client = MetricsClient(metrics={PODS: pods})
        usage, _ = resource_usage.collect(client, {(name, "missing") for name in names}, now, monotonic() + 5)
        self.assertEqual(usage["truncated"], True)
        self.assertEqual(usage["namespaces"], names[:len(usage["namespaces"])])
        self.assertTrue(39_900 - 90 < serialized_size(usage) <= 40_000, serialized_size(usage))

    def test_partial_mask(self):
        for flags, mask in (([], ""), ([0] * 9, ""), ([1], "8"), ([0, 1], "4"), ([0, 1, 0, 0, 1, 0], "48"), ([1] * 4, "f"),
                            ([0] * 7 + [1], "01"), ([1] * 5, "f8"), ([1, 0, 1, 0, 1, 0, 1, 1], "ab")):
            self.assertEqual(resource_usage.partial_mask(flags), mask, flags)

    def test_usage_never_costs_an_inventory_row(self):
        pods = [pod_metric("p", f"{i:03d}{'n' * 60}", ("99", "64Gi")) for i in range(500)]
        nodes = [{"metadata": meta(f"node-{i:03d}", f"uid-{i}")} for i in range(200)]
        fake = MetricsClient({"/api/v1/nodes": nodes, "/api/v1/pods": [pod(f"p-{i:04d}") for i in range(300)]},
                             {NODES: [node_metric(f"node-{i:03d}") for i in range(200)], PODS: pods})
        with tempfile.TemporaryDirectory() as directory:
            plain, full = (producer_for(directory, fake, resource_usage=flag) for flag in (False, True))

            def body(producer, budget):
                with patch("app.RESOURCE_INVENTORY_BUDGET_BYTES", budget):
                    snapshot = producer.snapshot_v2(include_resource_inventory=True)
                self.assertLessEqual(serialized_size(snapshot), budget)
                return snapshot

            def core(snapshot):
                inventory = snapshot["data"]["resourceInventory"]
                present = inventory.pop("usage", None)
                values = [row.pop("usage", "absent") for row in inventory["kinds"]["nodes"]["items"]]
                return json.dumps(snapshot), present, values

            size = serialized_size(body(plain, 10 ** 9))
            status_only = size + serialized_size(UNAVAILABLE) + len(',"usage":')
            with_nulls = status_only + 200 * len(',"usage":null')
            full_size = serialized_size(body(full, 10 ** 9))
            for budget, status, node in ((full_size, "observed", "value"), (full_size - 1, "unavailable", None),
                                         (with_nulls, "unavailable", None), (with_nulls - 1, "unavailable", "absent"),
                                         (status_only, "unavailable", "absent"), (status_only - 1, None, "absent"),
                                         (size, None, "absent"),
                                         # Dropping whole rows leaves a little room, enough for the status.
                                         (size // 2, "unavailable", "absent")):
                with self.subTest(status=status, node=node, budget=budget):
                    expected, _, _ = core(body(plain, budget))
                    actual, present, values = core(body(full, budget))
                    self.assertEqual(actual, expected, "the inventory is byte-identical with and without usage")
                    self.assertEqual(present and present["status"], status)
                    self.assertEqual({"value" if isinstance(value, dict) else value for value in values}, {node})

    def test_configuration_and_producer(self):
        enabled = {"OK_OBSERVER_SOURCE_MODE": "hosting-cluster", "OK_OBSERVER_RESOURCE_INVENTORY": "true"}
        self.assertFalse(ProducerConfig.from_environment(enabled).resource_usage)
        self.assertTrue(ProducerConfig.from_environment({**enabled, "OK_OBSERVER_RESOURCE_USAGE": "true"}).resource_usage)
        for environment in ({"OK_OBSERVER_RESOURCE_USAGE": "true"}, {**enabled, "OK_OBSERVER_RESOURCE_USAGE": "yes"},
                            {"OK_OBSERVER_SOURCE_MODE": "hosting-cluster", "OK_OBSERVER_RESOURCE_USAGE": "true"}):
            with self.assertRaises(ValueError):
                ProducerConfig.from_environment(environment)
        fake = MetricsClient()
        with tempfile.TemporaryDirectory() as directory:
            for flag in (False, True):
                producer = producer_for(directory, fake, resource_usage=flag)
                for _ in range(2):
                    inventory = producer.snapshot_v2(include_resource_inventory=True)["data"]["resourceInventory"]
                    self.assertEqual("usage" in inventory, flag)
                    self.assertEqual("usage" in inventory["kinds"]["nodes"]["items"][0], flag)
        self.assertEqual(len(fake.options), 2, "usage shares the 10 s inventory cache")


if __name__ == "__main__":
    unittest.main()
