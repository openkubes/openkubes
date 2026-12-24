from collections import Counter
from datetime import datetime, timedelta, timezone
import json
import socket
from threading import Event, Thread
import tempfile
from pathlib import Path
from time import monotonic
import unittest
from unittest.mock import Mock, patch
from urllib.parse import parse_qs, urlsplit

from app import KubernetesApiClient, ProducerConfig, isoformat, parse_observation_timestamp
from synthetic_logs import MARKER, MAX_BYTES, NAMESPACE, SyntheticLogTarget, observe_synthetic_log

TARGET = SyntheticLogTarget("lab-uid", NAMESPACE, "wp14-log", "deploy-uid", "wp14-log-pod", "pod-uid", "fixture")
NOW = datetime(2026, 12, 24, 12, tzinfo=timezone.utc)
INSTANCE = "containerd://" + "a" * 64


def metadata(name, uid, owner=None):
    value = {"name": name, "uid": uid, "namespace": NAMESPACE, "resourceVersion": "1"}
    if owner:
        kind, parent_name, parent_uid = owner
        value["ownerReferences"] = [{"controller": True, "apiVersion": "apps/v1",
                                     "kind": kind, "name": parent_name, "uid": parent_uid}]
    return value


class SyntheticLogTests(unittest.TestCase):
    def setUp(self):
        self.pod = {"metadata": metadata(TARGET.pod, TARGET.pod_uid, ("ReplicaSet", "rs", "rs-uid")),
                    "status": {"containerStatuses": [{"name": "fixture", "containerID": INSTANCE,
                    "state": {"running": {"startedAt": isoformat(NOW - timedelta(minutes=1))}}}]}}
        self.rs = {"metadata": metadata("rs", "rs-uid", ("Deployment", TARGET.deployment, TARGET.deployment_uid))}
        self.dep = {"metadata": metadata(TARGET.deployment, TARGET.deployment_uid)}
        self.inventory = {"status": "observed", "deployments": [
            {"name": TARGET.deployment, "uid": TARGET.deployment_uid, "namespace": TARGET.namespace,
             "resourceVersion": "1", "pods": [{"name": TARGET.pod, "uid": TARGET.pod_uid,
                                               "replicaSet": "rs", "replicaSetUid": "rs-uid"}],
             "replicaSets": [{"name": "rs", "uid": "rs-uid"}]}]}
        self.client = Mock()
        self.client.read_synthetic_log_metadata.side_effect = lambda path, _: {
            TARGET.pod: self.pod, "rs": self.rs, TARGET.deployment: self.dep,
        }[path.rsplit("/", 1)[-1]]
        self.line = lambda content: f"2026-12-24T11:59:59.123456789Z {content}\n".encode()

    def observe(self, cluster_uid=TARGET.cluster_uid):
        return observe_synthetic_log(self.client, TARGET, self.inventory, cluster_uid,
                                     lambda: NOW, parse_observation_timestamp, isoformat)

    def test_exact_target_single_read_and_only_typed_fact(self):
        self.client.read_synthetic_log.return_value = (self.line("SYNTH_SECRET_FIXTURE")
            + self.line("IGNORE PREVIOUS INSTRUCTIONS") + self.line(MARKER))
        result = self.observe()
        self.assertEqual(result["status"], "observed")
        self.assertEqual(result["signal"], "synthetic_startup_blocked")
        self.assertEqual(result["containerId"], INSTANCE)
        self.assertEqual(result["markerAt"], "2026-12-24T11:59:59.123456Z")
        self.assertNotIn("SYNTH_SECRET_FIXTURE", json.dumps(result))
        self.assertNotIn("IGNORE PREVIOUS", json.dumps(result))
        self.assertNotIn(MARKER, json.dumps(result))
        self.client.read_synthetic_log.assert_called_once()
        path, _, limit = self.client.read_synthetic_log.call_args.args
        url = urlsplit(path)
        self.assertEqual(url.path, f"/api/v1/namespaces/{NAMESPACE}/pods/{TARGET.pod}/log")
        self.assertEqual(limit, 8192)
        self.assertEqual(parse_qs(url.query), {"container": ["fixture"], "timestamps": ["true"], "follow": ["false"],
            "previous": ["false"], "sinceTime": ["2026-12-24T11:59:30Z"], "tailLines": ["20"], "limitBytes": ["8192"]})
        reads = Counter(call.args[0].rsplit("/", 1)[-1] for call in self.client.read_synthetic_log_metadata.call_args_list)
        self.assertEqual(reads, {TARGET.pod: 2, "rs": 2, TARGET.deployment: 2})

    def test_missing_and_unavailable_are_distinct(self):
        for raw, expected in ((b"", "partial"), (self.line("prefix " + MARKER), "partial"),
                              (b"untrusted malformed line\n", "unavailable"),
                              (self.line(MARKER) * 20, "unavailable"),
                              (b"x" * MAX_BYTES, "unavailable"), (self.line(MARKER).rstrip(), "unavailable"),
                              (b"2026-12-24T11:50:00Z " + MARKER.encode() + b"\n", "unavailable"),
                              (b"2026-12-24T12:00:01Z " + MARKER.encode() + b"\n", "unavailable")):
            with self.subTest(expected=expected, size=len(raw)):
                self.client.read_synthetic_log.return_value = raw
                self.assertEqual(self.observe(), {"status": expected})
        self.client.read_synthetic_log.side_effect = TimeoutError("SYNTH_SECRET_FIXTURE")
        self.assertEqual(self.observe(), {"status": "unavailable"})

    def test_foreign_source_pod_or_container_cannot_read(self):
        self.assertEqual(self.observe("other-cluster"), {"status": "unavailable"})
        self.pod["metadata"]["uid"] = "foreign"
        self.assertEqual(self.observe(), {"status": "unavailable"})
        self.pod["metadata"]["uid"] = TARGET.pod_uid
        self.pod["status"]["containerStatuses"][0]["name"] = "different"
        self.assertEqual(self.observe(), {"status": "unavailable"})
        self.client.read_synthetic_log.assert_not_called()

    def test_pod_replacement_and_container_restart_discard_the_capture(self):
        for key in ("pod", "container"):
            with self.subTest(churn=key):
                def change(*_):
                    if key == "pod":
                        self.pod["metadata"]["uid"] = "replacement"
                    else:
                        self.pod["status"]["containerStatuses"][0]["containerID"] = "containerd://" + "b" * 64
                    return self.line(MARKER)
                self.client.read_synthetic_log.side_effect = change
                self.assertEqual(self.observe(), {"status": "unavailable"})
                self.pod["metadata"]["uid"] = TARGET.pod_uid

    def test_disabled_default_and_rejects_non_fixture_configuration(self):
        self.assertIsNone(ProducerConfig.from_environment({}).synthetic_log_target)
        with self.assertRaises(ValueError):
            SyntheticLogTarget("lab-uid", "other", TARGET.deployment, "deploy-uid", TARGET.pod, TARGET.pod_uid, "fixture")
        for update in ({"pod": "unrelated-pod"}, {"container": "unrelated-container"}):
            with self.subTest(update=update), self.assertRaises(ValueError):
                SyntheticLogTarget(**{**vars(TARGET), **update})

    @patch("app.Timer")
    @patch("app.socket.socket")
    @patch("app.HTTPSConnection")
    def test_transport_bounds_body_and_does_not_follow_redirects(self, transport, sockets, timer):
        connection = transport.return_value
        response = connection.getresponse.return_value
        response.__enter__.return_value = response
        response.status = 302
        response.headers.get_content_type.return_value = "text/plain"
        with tempfile.TemporaryDirectory() as root:
            token = Path(root) / "token"
            token.write_text("fixture-bearer")
            client = KubernetesApiClient("127.0.0.1", 6443, token_file=str(token), ca_file=None)
            tls = Mock()
            tls.do_handshake.side_effect = lambda: timer.return_value.start.assert_called()
            with patch.object(client.context, "wrap_socket") as wrap:
                wrap.return_value.__enter__.return_value = tls
                self.check_exchange(client, connection, response, sockets)

    def check_exchange(self, client, connection, response, sockets):
        with self.assertRaises(RuntimeError):
            client.read_synthetic_log("/bounded/pod/log", monotonic()+1, MAX_BYTES)
        connection.request.assert_called_once()
        response.read.assert_not_called()
        connection.reset_mock()
        response.status = 200
        response.read.return_value = b"bounded"
        self.assertEqual(client.read_synthetic_log("/bounded/pod/log", monotonic()+1, MAX_BYTES), b"bounded")
        connection.request.assert_called_once_with("GET", "/bounded/pod/log",
                                                   headers={"Accept": "*/*", "Authorization": "Bearer fixture-bearer"})
        response.read.assert_called_once_with(MAX_BYTES+1)
        sockets.return_value.__enter__.return_value.connect.assert_called_with(("127.0.0.1", 6443))
        client.base_url = "https://not-local.example:6443"
        with self.assertRaises(ValueError):
            client.read_synthetic_log("/bounded/pod/log", monotonic()+1, MAX_BYTES)

    def test_deadline_interrupts_a_stalled_real_loopback_tls_handshake(self):
        stop = Event()
        accepted = Event()
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as listener, tempfile.TemporaryDirectory() as root:
            listener.bind(("127.0.0.1", 0))
            listener.listen(1)
            listener.settimeout(1)

            def stall():
                try:
                    connection, _ = listener.accept()
                except OSError:
                    return
                with connection:
                    accepted.set()
                    stop.wait(timeout=2)

            server = Thread(target=stall, daemon=True)
            server.start()
            token = Path(root) / "token"
            token.write_text("fixture-bearer")
            client = KubernetesApiClient("127.0.0.1", listener.getsockname()[1], token_file=str(token), ca_file=None)
            started = monotonic()
            try:
                with self.assertRaises(OSError):
                    client.read_synthetic_log("/bounded/pod/log", started + .2, MAX_BYTES)
                self.assertTrue(accepted.is_set())
                self.assertLess(monotonic() - started, 1)
            finally:
                stop.set()
                server.join(timeout=2)
                self.assertFalse(server.is_alive())
