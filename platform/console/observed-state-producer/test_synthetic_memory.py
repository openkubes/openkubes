from copy import deepcopy
from datetime import datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Event, Thread
from time import monotonic
import unittest
from unittest.mock import Mock, patch

from app import ProducerConfig
from synthetic_memory import MAX_BYTES, METRIC, SyntheticMemoryTarget, observe_memory, read_series, summarize


class SyntheticMemoryTests(unittest.TestCase):
    def setUp(self):
        self.target = SyntheticMemoryTarget("cluster-uid", "deployment-uid", "wp14-metrics-test", "pod-uid", 9091)
        self.now = datetime(2026, 12, 24, 12, tzinfo=timezone.utc)
        self.instance = "containerd://" + "a" * 64
        self.row = {
            "metric": {"__name__": METRIC, "namespace": self.target.namespace, "pod": self.target.pod,
                       "container": "fixture",
                       "id": "/kubepods.slice/kubepods-burstable-podpod_uid.slice/cri-containerd-" + "a" * 64 + ".scope"},
            "values": [[self.now.timestamp() - 24, "1234"], [self.now.timestamp() - 4, "54000000"]],
        }

    def summarize(self, series):
        payload = {"status": "success", "data": {"resultType": "matrix", "result": series}}
        return summarize(payload, self.target, self.instance, self.now - timedelta(seconds=55), self.now)

    def test_accepts_two_distinct_real_sample_times_and_byte_values(self):
        self.assertEqual(self.summarize([self.row])[1], [1234, 54000000])
        self.assertIsNone(self.summarize([]))
        self.assertIsNone(self.summarize([self.row, self.row]))

    def test_rejects_replaced_container_wrong_metric_and_bad_timestamps(self):
        for changes in (
            {"metric": {**self.row["metric"], "id": self.row["metric"]["id"].replace("a" * 64, "b" * 64)}},
            {"metric": {**self.row["metric"], "__name__": "memory_megabytes"}},
            {"values": [self.row["values"][0], self.row["values"][0]]},
            {"values": [[self.now.timestamp() - 51, "12"], [self.now.timestamp() - 28, "23"]]},
            {"values": [self.row["values"][0], [self.now.timestamp() + 1, "23"]]},
            {"values": [self.row["values"][0], [self.now.timestamp() - 4, "NaN"]]},
        ):
            with self.subTest(changes=changes):
                self.assertIsNone(self.summarize([{**deepcopy(self.row), **changes}]))

    def test_default_off_and_nonfixture_configuration_rejected(self):
        self.assertIsNone(ProducerConfig.from_environment({}).synthetic_memory_target)
        with self.assertRaises(ValueError):
            SyntheticMemoryTarget(self.target.cluster_uid, self.target.deployment_uid, self.target.pod,
                                  self.target.pod_uid, 9091, namespace="unrelated")

    def test_limit_mismatch_or_container_churn_withholds_projection(self):
        client = Mock()
        parse = datetime.fromisoformat
        inventory = {"status": "observed", "deployments": [
            {"namespace": self.target.namespace, "name": self.target.deployment},
        ]}
        limit = {"spec": {"containers": [{"name": "fixture", "resources": {"limits": {"memory": "32Mi"}}}]}}
        client.read_synthetic_log_metadata.return_value = limit
        with patch("synthetic_memory.owned_pod", return_value={"uid": "rs"}), patch("synthetic_memory.read_series") as read:
            self.assertEqual(observe_memory(client, self.target, inventory, self.target.cluster_uid,
                                           lambda: self.now, parse, datetime.isoformat), {"status": "unavailable"})
            read.assert_not_called()
            limit["spec"]["containers"][0]["resources"]["limits"]["memory"] = "64Mi"
            snapshots = [(self.instance, self.now), ("containerd://" + "b" * 64, self.now)]
            with patch("synthetic_memory.current_container", side_effect=snapshots):
                self.assertEqual(observe_memory(client, self.target, inventory, self.target.cluster_uid,
                                               lambda: self.now, parse, datetime.isoformat), {"status": "unavailable"})
            read.assert_called_once()

    def test_loopback_rejects_oversized_and_interrupts_slow_responses(self):
        release = Event()

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                if "port-delay" in self.path:
                    release.wait(timeout=2)
                    return
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(b"x" * (MAX_BYTES + 1))

            def log_message(self, *_):
                pass

        with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server:
            thread = Thread(target=server.serve_forever, kwargs={"poll_interval": 0.05}, daemon=True)
            thread.start()
            try:
                port = server.server_port
                oversize = SyntheticMemoryTarget("cluster-uid", "deployment-uid", "wp14-metrics-test", "pod-uid", port)
                delay = SyntheticMemoryTarget("cluster-uid", "deployment-uid", "wp14-metrics-port-delay", "pod-uid", port)
                with self.assertRaises(ValueError):
                    read_series(oversize, monotonic() + 1)
                start = monotonic()
                # A peer close or socket timeout both fail the same bounded read closed.
                with self.assertRaises((OSError, EOFError)):
                    read_series(delay, start + 0.2)
                self.assertLess(monotonic() - start, 1)
            finally:
                release.set()
                server.shutdown()
                thread.join(timeout=2)
                self.assertFalse(thread.is_alive())
