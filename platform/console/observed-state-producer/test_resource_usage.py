import json
import tempfile
import unittest
from unittest.mock import Mock

import resource_inventory
import resource_usage
from app import RESOURCE_INVENTORY_BUDGET_BYTES, KubernetesApiClient, ObservedStateProducer, ProducerConfig, serialized_size
from test_app import NOW, hosting_observation
from test_ownership import tenant_map
from test_resource_inventory import SECRET, TS, FakeClient, full_cluster, http_error, meta

NODES, PODS = resource_usage.NODES_PATH, resource_usage.PODS_PATH
OLD, NEW = "2026-12-25T09:59:30Z", "2026-12-25T09:59:45Z"


def metric(name, namespace=None, timestamp=NEW, window="15.5s", **fields):
    return {"metadata": {"name": name, "labels": {"token": SECRET}, **({"namespace": namespace} if namespace else {})},
            "timestamp": timestamp, "window": window, **fields}


def node_metric(name, cpu="250m", memory="1Gi", **fields):
    return metric(name, usage={"cpu": cpu, "memory": memory}, **fields)


def pod_metric(name, namespace, *usage, **fields):
    return metric(name, namespace, containers=[{"name": SECRET, "usage": {"cpu": cpu, "memory": memory}} for cpu, memory in usage],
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
        return {"metadata": {}, "items": self.metrics[path]}


def usage_of(**options):
    return resource_usage.collect(MetricsClient(**options))


class ResourceUsageTests(unittest.TestCase):
    def test_usage_is_summed_per_namespace_and_attached_to_nodes(self):
        nodes = [{"metadata": meta(name, f"{name}-uid")} for name in ("node-a", "node-b")]
        client = MetricsClient({"/api/v1/nodes": nodes}, {
            NODES: [node_metric("node-a", "86319344n", "1961792Ki", window="10s")],
            PODS: [pod_metric("web-1", "demo", ("672830n", "25Mi"), ("1m", "512")),
                   pod_metric("web-2", "demo", ("2u", "1Ki"), timestamp=OLD, window="1m0s"),
                   pod_metric("dns", "kube-system", ("0", "18728Ki"))]})
        inventory = resource_inventory.observe(client, "cluster-x", TS, usage=True)
        self.assertEqual(inventory["usage"], {
            "status": "observed", "source": "metrics-server", "observedAt": OLD, "window": "1m0s", "truncated": False,
            "byNamespace": [{"namespace": "demo", "cpu": "1674830n", "memory": str(25 * 1024 ** 2 + 512 + 1024)},
                            {"namespace": "kube-system", "cpu": "0n", "memory": "18728Ki"}]})
        self.assertEqual([item["usage"] for item in inventory["kinds"]["nodes"]["items"]],
                         [{"cpu": "86319344n", "memory": "1961792Ki"}, None], "an unreported node is null, never 0")
        body = json.dumps(inventory)
        for leaked in (SECRET, "web-1", "web-2", "dns", "containers"):
            self.assertNotIn(leaked, body)

    def test_disabled_usage_reads_and_adds_nothing(self):
        client = MetricsClient()
        inventory = resource_inventory.observe(client, "cluster-x", TS)
        self.assertNotIn("usage", inventory)
        self.assertNotIn("usage", inventory["kinds"]["nodes"]["items"][0])
        self.assertEqual(client.options, [])

    def test_no_failure_changes_the_inventory(self):
        plain = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)
        cases = [(http_error(code), status) for code, status in
                 ((401, "forbidden"), (403, "forbidden"), (404, "unavailable"), (500, "unavailable"), (503, "unavailable"))]
        cases += [(error, "unavailable") for error in
                  (TimeoutError(), RuntimeError("over the response limit"), ValueError(), KeyError("x"), Exception("IncompleteRead"))]
        for path in (NODES, PODS):
            for error, status in cases:
                with self.subTest(path=path, error=repr(error)):
                    inventory = resource_inventory.observe(MetricsClient(errors={path: error}), "cluster-x", TS, usage=True)
                    self.assertEqual(inventory.pop("usage"), {"status": status, "source": "metrics-server"})
                    self.assertEqual([item.pop("usage") for item in inventory["kinds"]["nodes"]["items"]], [None])
                    self.assertEqual(inventory, plain)

    def test_a_forbidden_node_kind_still_allows_usage(self):
        client = MetricsClient()
        client.errors = {"/api/v1/nodes": http_error(403)}
        inventory = resource_inventory.observe(client, "cluster-x", TS, usage=True)
        self.assertEqual(inventory["kinds"]["nodes"], {"status": "forbidden", "truncated": False})
        self.assertEqual(inventory["usage"]["status"], "observed")

    def test_incompatible_lists_are_unavailable(self):
        for path in (NODES, PODS):
            for items in (None, {}, "x"):
                with self.subTest(path=path, items=items):
                    self.assertEqual(usage_of(metrics={path: items}), ({"status": "unavailable", "source": "metrics-server"}, {}))
        for items in ([], ["x", None], [node_metric("node-a", cpu=None)], [node_metric("Not A Node")]):
            with self.subTest(nodes=items):
                self.assertEqual(usage_of(metrics={NODES: items})[0]["status"], "unavailable", "nothing measured is not observed")

    def test_entries_that_are_not_objects_are_skipped(self):
        usage, nodes = usage_of(metrics={NODES: ["x", None, node_metric("node-a")], PODS: [1, pod_metric("p", "demo", ("1m", "1Ki"))]})
        self.assertEqual((usage["status"], list(nodes), len(usage["byNamespace"])), ("observed", ["node-a"], 1))

    def test_invalid_node_samples_are_absent(self):
        broken = {"cpu": {"cpu": "-1"}, "no-memory": {"memory": None}, "number": {"cpu": 1}, "exponent": {"cpu": "1e3"},
                  "unit": {"memory": "1Xi"}, "huge": {"memory": "99999999999999999999Ei"}, "stamp": {"timestamp": "yesterday"},
                  "no-stamp": {"timestamp": None}, "window": {"window": ""}, "no-window": {"window": None}}
        usage, nodes = usage_of(metrics={NODES: [node_metric("good"), *(node_metric(name, **fields) for name, fields in broken.items())]})
        self.assertEqual((usage["status"], list(nodes)), ("observed", ["good"]))

    def test_a_namespace_with_an_unreadable_pod_is_left_out(self):
        good = pod_metric("good", "demo", ("1m", "1Ki"))
        for bad in (pod_metric("bad", "demo", ("1m", "1Ki"), (None, "1Ki")), pod_metric("bad", "demo", ("1m", "x")),
                    pod_metric("bad", "demo"), metric("bad", "demo"), metric("bad", "demo", containers=["x"]),
                    pod_metric("bad", "demo", ("1m", "1Ki"), timestamp="x")):
            for pods in ([good, bad], [bad, good]):
                with self.subTest(pods=pods):
                    usage, _ = usage_of(metrics={PODS: [*pods, pod_metric("other", "other", ("1m", "1Ki"))]})
                    self.assertEqual([item["namespace"] for item in usage["byNamespace"]], ["other"])
        usage, _ = usage_of(metrics={PODS: [good, pod_metric("x", "Not_Valid", ("1m", "1Ki")), pod_metric("x", None, ("1m", "1Ki"))]})
        self.assertEqual([item["namespace"] for item in usage["byNamespace"]], ["demo"])

    def test_namespaces_are_bounded_and_marked(self):
        for count, truncated in ((500, False), (501, True)):
            usage, _ = usage_of(metrics={PODS: [pod_metric("p", f"ns-{i:04d}", ("1m", "1Ki")) for i in reversed(range(count))]})
            self.assertEqual((len(usage["byNamespace"]), usage["truncated"]), (500, truncated))
            self.assertEqual(usage["byNamespace"][0]["namespace"], "ns-0000")

    def test_usage_runs_last_with_its_own_shared_budget(self):
        client = MetricsClient()
        resource_inventory.observe(client, "cluster-x", TS, usage=True)
        self.assertEqual([call[0] for call in client.calls[-2:]], [NODES, PODS])
        self.assertEqual(len(client.calls), 21)
        for timeout, max_bytes in client.options:
            self.assertTrue(0 < timeout <= 1.0)
            self.assertEqual(max_bytes, 4 * 1024 * 1024)
        client, ticks = MetricsClient(), iter([0, 0, 0.75])
        resource_usage.collect(client, clock=lambda: next(ticks))
        self.assertEqual([timeout for timeout, _ in client.options], [1.0, 0.25])
        client, ticks = MetricsClient(), iter([0, 0, 1.0])
        self.assertEqual(resource_usage.collect(client, clock=lambda: next(ticks))[0]["status"], "unavailable")
        self.assertEqual(len(client.options), 1, "no Pod request after the budget is spent")

    def test_quantities_are_exact(self):
        for value, factor, expected in (("1", 10 ** 9, 10 ** 9), ("250m", 10 ** 9, 250_000_000), ("1.5", 10 ** 9, 1_500_000_000),
                                        ("7u", 10 ** 9, 7000), ("9n", 10 ** 9, 9), ("1k", 1, 1000), ("2G", 1, 2 * 10 ** 9),
                                        ("3Ki", 1, 3072), ("1.5Gi", 1, 1_610_612_736), ("2Ti", 1, 2 * 1024 ** 4)):
            self.assertEqual(resource_usage.amount(value, factor), expected, value)
        for value, seconds in (("15.683s", "15.683"), ("1m0s", "60"), ("1h2m3s", "3723"), ("2m", "120")):
            self.assertEqual(str(resource_usage.window_seconds(value)), seconds)

    def test_request_has_no_query_and_keeps_its_bounds(self):
        client = Mock(spec=KubernetesApiClient)
        KubernetesApiClient.list_metrics(client, PODS, timeout=0.5, max_bytes=10)
        client._get_json.assert_called_once_with("/apis/metrics.k8s.io/v1beta1/pods", timeout=0.5, max_bytes=10)

    def test_usage_keeps_the_transport_budget(self):
        pods = [pod_metric("p", f"{i:03d}{'n' * 60}", ("99", "64Gi")) for i in range(500)]
        usage, _ = usage_of(metrics={PODS: pods})
        print(f"\n500 namespaces with 63-character names: {serialized_size(usage)} bytes")
        nodes = [{"metadata": meta(f"node-{i:03d}", f"uid-{i}")} for i in range(200)]
        client = MetricsClient({"/api/v1/nodes": nodes}, {NODES: [node_metric(f"node-{i:03d}") for i in range(200)], PODS: pods})
        snapshot = {"data": {"resourceInventory": resource_inventory.observe(client, "cluster-x", TS, usage=True)}}
        self.assertLess(serialized_size(snapshot), RESOURCE_INVENTORY_BUDGET_BYTES)
        resource_inventory.fit(snapshot, serialized_size(usage) + 20_000, serialized_size)
        inventory = snapshot["data"]["resourceInventory"]
        self.assertEqual(len(inventory["usage"]["byNamespace"]), 500)
        self.assertTrue(inventory["kinds"]["nodes"]["truncated"])

    def test_configuration_and_producer(self):
        enabled = {"OK_OBSERVER_SOURCE_MODE": "hosting-cluster", "OK_OBSERVER_RESOURCE_INVENTORY": "true"}
        self.assertFalse(ProducerConfig.from_environment(enabled).resource_usage)
        self.assertTrue(ProducerConfig.from_environment({**enabled, "OK_OBSERVER_RESOURCE_USAGE": "true"}).resource_usage)
        for environment in ({"OK_OBSERVER_RESOURCE_USAGE": "true"}, {**enabled, "OK_OBSERVER_RESOURCE_USAGE": "yes"},
                            {"OK_OBSERVER_SOURCE_MODE": "hosting-cluster", "OK_OBSERVER_RESOURCE_USAGE": "true"}):
            with self.assertRaises(ValueError):
                ProducerConfig.from_environment(environment)
        fake, client = MetricsClient(), Mock()
        client.read_hosting_cluster.return_value = hosting_observation()
        client.list_resource_page.side_effect, client.list_metrics.side_effect = fake.list_resource_page, fake.list_metrics
        with tempfile.TemporaryDirectory() as directory:
            owners = tenant_map(directory, {"management/ok-mgmt": "platform", "hosting/ok-shared": "team-a"})
            for flag in (False, True):
                producer = ObservedStateProducer(client, ProducerConfig(
                    source_mode="hosting-cluster", resource_inventory=True, resource_usage=flag, ownership_file=owners), now=lambda: NOW)
                for _ in range(2):
                    inventory = producer.snapshot_v2(include_resource_inventory=True)["data"]["resourceInventory"]
                    self.assertEqual("usage" in inventory, flag)
        self.assertEqual(len(fake.options), 2, "usage shares the 10 s inventory cache")


if __name__ == "__main__":
    unittest.main()
