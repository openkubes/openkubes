import io
import json
import ssl
import subprocess
import tempfile
import threading
import unittest
from contextlib import closing, contextmanager, redirect_stdout
from datetime import datetime, timezone
from http.client import HTTPSConnection, RemoteDisconnected
from pathlib import Path
from time import monotonic
from unittest.mock import Mock, patch

from app import (
    QUERY_PATH,
    QUERY_V2_PATH,
    ObservedStateProducer,
    ProducerConfig,
    ReloadingTlsServer,
    TlsConfig,
    client_identity_matches,
    handler_for,
    valid_client_identity,
    server_tls_context,
    tls_file_state,
)
from test_app import claim, claim_list


NOW = datetime(2026, 8, 22, 9, 0, tzinfo=timezone.utc)
EXPECTED_IDENTITY = "spiffe://openkubes.io/ns/openkubes-console/sa/ok-console"
LOCAL_NAME = "ok-console-console.openkubes.svc"
LOCAL_IDENTITY = f"dns:{LOCAL_NAME}"
HANDSHAKE_OK = "observed-state-producer TLS handshake ok client_cert=yes"
EXPECTED_URI = ("URI", EXPECTED_IDENTITY)
EXTRA_URI = ("URI", "spiffe://openkubes.io/ns/openkubes-console/sa/other-client")
DNS_SAN = ("DNS", "console.example.test")
MULTI_URI_SANS = {
    "extra-uri-first": (EXTRA_URI, EXPECTED_URI),
    "extra-uri-last": (EXPECTED_URI, EXTRA_URI),
    "duplicate-uri": (EXPECTED_URI, EXPECTED_URI),
}
NONMATCHING_SANS = {
    "no-san": (),
    "dns-only": (DNS_SAN,),
    "foreign-domain": (("URI", EXPECTED_IDENTITY.replace("openkubes.io", "example.org")),),
    "wrong-path": (("URI", EXPECTED_IDENTITY + "/extra"),),
    "case-variant": (("URI", EXPECTED_IDENTITY.replace("openkubes.io", "OpenKubes.io")),),
    "trailing-slash": (("URI", EXPECTED_IDENTITY + "/"),),
    "percent-encoded": (("URI", EXPECTED_IDENTITY.replace("ok-console", "%6Fk-console")),),
}


def openssl(*arguments: str) -> None:
    subprocess.run(
        ["openssl", *arguments],
        check=True,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )


def issue_certificate(
    root: Path, name: str, ca_name: str, extended_usage: str, san: str = "", *, san_config: str = "",
) -> None:
    openssl("genrsa", "-out", str(root / f"{name}.key"), "2048")
    openssl(
        "req", "-new", "-key", str(root / f"{name}.key"),
        "-subj", f"/CN={name}", "-out", str(root / f"{name}.csr"),
    )
    extension = root / f"{name}.ext"
    lines = [f"extendedKeyUsage={extended_usage}", "authorityKeyIdentifier=keyid,issuer", "subjectKeyIdentifier=hash"]
    if san:
        lines.append(f"subjectAltName={san}")
    extension.write_text("\n".join(lines) + "\n" + san_config, encoding="utf-8")
    openssl(
        "x509", "-req", "-in", str(root / f"{name}.csr"),
        "-CA", str(root / f"{ca_name}.crt"), "-CAkey", str(root / f"{ca_name}.key"),
        "-CAcreateserial", "-days", "1", "-sha256", "-extfile", str(extension),
        "-out", str(root / f"{name}.crt"),
    )


def create_test_pki(root: Path) -> None:
    for ca_name in ("trusted-ca", "rogue-ca"):
        openssl("genrsa", "-out", str(root / f"{ca_name}.key"), "2048")
        openssl(
            "req", "-x509", "-new", "-key", str(root / f"{ca_name}.key"),
            "-sha256", "-days", "1", "-subj", f"/CN={ca_name}",
            "-addext", "basicConstraints=critical,CA:TRUE",
            "-addext", "keyUsage=critical,keyCertSign,cRLSign",
            "-out", str(root / f"{ca_name}.crt"),
        )
    issue_certificate(root, "localhost", "trusted-ca", "serverAuth", "DNS:localhost,IP:127.0.0.1")
    for name, entries in {
        "console-bff": (EXPECTED_URI,),
        "console-bff-with-dns": (EXPECTED_URI, DNS_SAN),
        **MULTI_URI_SANS,
        **NONMATCHING_SANS,
    }.items():
        san = ",".join(f"{kind}:{value}" for kind, value in entries)
        issue_certificate(root, name, "trusted-ca", "clientAuth", san)
    issue_certificate(
        root, "console-bff-with-dirname", "trusted-ca", "clientAuth",
        f"URI:{EXPECTED_IDENTITY},dirName:observer_dn", san_config="[observer_dn]\nCN=fixture\n",
    )
    issue_certificate(root, "old-console", "trusted-ca", "clientAuth", "URI:spiffe://openkubes.io/ns/openkubes-console/sa/ok-console-bff")
    issue_certificate(root, "other-client", "trusted-ca", "clientAuth", "URI:spiffe://openkubes.io/ns/openkubes-console/sa/other-client")
    issue_certificate(root, "wrong-purpose", "trusted-ca", "serverAuth")
    issue_certificate(root, "rogue-client", "rogue-ca", "clientAuth", f"DNS:{DNS_SAN[1]}")
    # Local per-installation identity: this installation's CA (trusted-ca) and another installation's CA (rogue-ca).
    issue_certificate(root, "local-console", "trusted-ca", "clientAuth", f"DNS:{LOCAL_NAME}")
    issue_certificate(root, "local-console-other-name", "trusted-ca", "clientAuth", "DNS:other-console.openkubes.svc")
    issue_certificate(root, "local-console-two-names", "trusted-ca", "clientAuth", f"DNS:{LOCAL_NAME},DNS:other-console.openkubes.svc")
    issue_certificate(root, "local-console-with-uri", "trusted-ca", "clientAuth", f"DNS:{LOCAL_NAME},URI:{EXPECTED_IDENTITY}")
    issue_certificate(root, "other-installation-console", "rogue-ca", "clientAuth", f"DNS:{LOCAL_NAME}")
    issue_certificate(root, "renewed-server", "trusted-ca", "serverAuth", "DNS:localhost,IP:127.0.0.1")
    issue_certificate(root, "renewed-client", "rogue-ca", "clientAuth", f"URI:{EXPECTED_IDENTITY}")
    issue_certificate(root, "renewed-multi-uri", "rogue-ca", "clientAuth", f"URI:{EXPECTED_IDENTITY},URI:{EXTRA_URI[1]}")


class ClientIdentityTests(unittest.TestCase):
    def test_one_exact_uri_is_accepted_with_or_without_other_san_types(self):
        for entries in (
            (EXPECTED_URI,),
            (DNS_SAN, EXPECTED_URI, ("IP Address", "127.0.0.1"), ("email", "console@example.test")),
        ):
            with self.subTest(entries=entries):
                self.assertTrue(client_identity_matches({"subjectAltName": entries}, EXPECTED_IDENTITY))

    def test_expected_uri_is_accepted_with_directory_name_san(self):
        directory_name = ("DirName", ((("commonName", "fixture"),),))
        certificate = {"subjectAltName": (EXPECTED_URI, directory_name)}
        self.assertTrue(client_identity_matches(certificate, EXPECTED_IDENTITY))

    def test_multiple_absent_or_nonmatching_uris_are_denied(self):
        for name, entries in (MULTI_URI_SANS | NONMATCHING_SANS).items():
            with self.subTest(name=name):
                self.assertFalse(client_identity_matches({"subjectAltName": entries}, EXPECTED_IDENTITY))

    def test_missing_or_malformed_san_data_is_denied(self):
        for certificate in ({}, {"subjectAltName": None}, {"subjectAltName": 42}, {"subjectAltName": ()}):
            with self.subTest(certificate=certificate):
                self.assertFalse(client_identity_matches(certificate, EXPECTED_IDENTITY))

        for entry in (
            list(DNS_SAN),
            None,
            ("URI",),
            ("URI", EXPECTED_IDENTITY, "extra"),
            ("URI", None),
            ("URI", 42),
            (None, "value"),
        ):
            with self.subTest(entry=entry):
                certificate = {"subjectAltName": (EXPECTED_URI, entry)}
                self.assertFalse(client_identity_matches(certificate, EXPECTED_IDENTITY))


class LocalIdentityTests(unittest.TestCase):
    def test_local_identity_configuration_is_scoped_to_in_cluster_service_names(self):
        for identity in (LOCAL_IDENTITY, "dns:a.svc", EXPECTED_IDENTITY):
            self.assertTrue(valid_client_identity(identity), identity)
        for identity in ("dns:", "dns:.svc", "dns:console.example.com", "dns:Console.ns.svc", "dns:a.svc.", "dns:*.ns.svc",
                         "dns:a b.svc", "console.ns.svc", "https://console.ns.svc", "dns:" + "a" * 250 + ".svc"):
            self.assertFalse(valid_client_identity(identity), identity)

    def test_local_identity_requires_exactly_one_matching_dns_name_and_no_uri(self):
        self.assertTrue(client_identity_matches({"subjectAltName": (("DNS", LOCAL_NAME),)}, LOCAL_IDENTITY))
        for entries in ((), (("DNS", "other.openkubes.svc"),), (("DNS", LOCAL_NAME), ("DNS", "other.openkubes.svc")),
                        (("DNS", LOCAL_NAME), EXPECTED_URI), (EXPECTED_URI,), (("DNS", LOCAL_NAME.upper()),), (("DNS", LOCAL_NAME + "."),)):
            with self.subTest(entries=entries):
                self.assertFalse(client_identity_matches({"subjectAltName": entries}, LOCAL_IDENTITY))

    def test_spiffe_identity_is_never_satisfied_by_a_dns_name(self):
        self.assertFalse(client_identity_matches({"subjectAltName": (("DNS", EXPECTED_IDENTITY),)}, EXPECTED_IDENTITY))
        self.assertFalse(client_identity_matches({"subjectAltName": (("DNS", LOCAL_NAME),)}, EXPECTED_IDENTITY))


class LocalIdentityBoundaryTests(unittest.TestCase):
    """Real TLS: a Producer configured with this installation's CA and local identity."""

    @classmethod
    def setUpClass(cls):
        cls.temporary_directory = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.temporary_directory.cleanup)
        cls.root = Path(cls.temporary_directory.name)
        create_test_pki(cls.root)

        class Client:
            def list_cluster_claims(self, _namespace):
                return claim_list(claim())

        producer = ObservedStateProducer(Client(), ProducerConfig(), now=lambda: NOW)
        cls.handler = staticmethod(handler_for(producer, expected_client_identity=LOCAL_IDENTITY))
        cls.tls = TlsConfig(
            certificate_file=cls.root / "localhost.crt", private_key_file=cls.root / "localhost.key",
            client_ca_file=cls.root / "trusted-ca.crt", expected_client_identity=LOCAL_IDENTITY,
        )

    def setUp(self):
        self.server = ReloadingTlsServer(("127.0.0.1", 0), self.handler, self.tls)
        self.thread = threading.Thread(target=self.server.serve_forever, kwargs={"poll_interval": 0.02}, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=2)

    def request(self, identity: str | None):
        context = ssl.create_default_context(cafile=self.root / "trusted-ca.crt")
        if identity:
            context.load_cert_chain(self.root / f"{identity}.crt", self.root / f"{identity}.key")
        connection = HTTPSConnection("localhost", self.server.server_port, context=context, timeout=3)
        try:
            connection.request("GET", QUERY_PATH)
            response = connection.getresponse()
            return response.status, json.loads(response.read())
        finally:
            connection.close()

    def test_this_installations_console_is_authenticated(self):
        status, _ = self.request("local-console")
        self.assertNotEqual(status, 403)

    def test_wrong_name_extra_name_uri_or_spiffe_certificates_are_denied(self):
        for identity in (None, "local-console-other-name", "local-console-two-names", "local-console-with-uri", "console-bff", "console-bff-with-dns"):
            with self.subTest(identity=identity):
                self.assertEqual(self.request(identity), (403, {"error": "workload_identity_required"}))

    def test_another_installations_console_fails_the_handshake(self):
        # Same service name, signed by a different installation's CA: never reaches the identity check.
        with self.assertRaises((ssl.SSLError, ConnectionError)):
            self.request("other-installation-console")


class MutualTlsBoundaryTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temporary_directory = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.temporary_directory.cleanup)
        cls.root = Path(cls.temporary_directory.name)
        create_test_pki(cls.root)

        class Client:
            def list_cluster_claims(self, _namespace):
                return claim_list(claim())

        # The v2 projection requires tenant allocations before it can return 200.
        ownership_file = cls.root / "ownership.json"
        ownership_file.write_text(json.dumps({"tenants": {
            "management/ok-mgmt": "console-test",
            "claim/openkubes-system/ok-ai": "console-test",
        }}), encoding="utf-8")
        producer = ObservedStateProducer(
            Client(), ProducerConfig(ownership_file=str(ownership_file)), now=lambda: NOW,
        )
        cls.handler = staticmethod(handler_for(producer, expected_client_identity=EXPECTED_IDENTITY))
        cls.tls = TlsConfig(
            certificate_file=cls.root / "localhost.crt",
            private_key_file=cls.root / "localhost.key",
            client_ca_file=cls.root / "trusted-ca.crt",
            expected_client_identity=EXPECTED_IDENTITY,
        )

    def setUp(self):
        self.server = ReloadingTlsServer(("127.0.0.1", 0), self.handler, self.tls)
        self.server.daemon_threads = False
        self.thread = threading.Thread(target=self.server.serve_forever, kwargs={"poll_interval": 0.02}, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=2)

    def context(self, identity: str | None = None) -> ssl.SSLContext:
        context = ssl.create_default_context(cafile=self.root / "trusted-ca.crt")
        context.minimum_version = ssl.TLSVersion.TLSv1_2
        if identity:
            context.load_cert_chain(self.root / f"{identity}.crt", self.root / f"{identity}.key")
        return context

    def request(self, path: str, identity: str | None = None, *, server=None):
        connection = HTTPSConnection("localhost", (server or self.server).server_port, context=self.context(identity), timeout=3)
        try:
            connection.request("GET", path)
            response = connection.getresponse()
            body = json.loads(response.read())
            return response, body
        finally:
            connection.close()

    @contextmanager
    def reloadable_server(self, *, clock=monotonic, handler=None):
        with tempfile.TemporaryDirectory(dir=self.root) as directory:
            projected = Path(directory)
            for filename in ("tls.crt", "tls.key", "client-ca.crt"):
                (projected / filename).symlink_to(f"..data/{filename}")
            self.project_tls(projected, "initial")
            tls = TlsConfig(projected / "tls.crt", projected / "tls.key", projected / "client-ca.crt", EXPECTED_IDENTITY, 17)
            with ReloadingTlsServer(("127.0.0.1", 0), handler or self.handler, tls, clock=clock) as server:
                # Join request workers before leaving the fixture, even if the client already read the body.
                server.daemon_threads = False
                thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.02}, daemon=True)
                thread.start()
                try:
                    yield server, projected
                finally:
                    server.shutdown()
                    thread.join(timeout=2)

    @contextmanager
    def capture_request_logs(self, *, handler=None):
        stdout = io.StringIO()
        flushed_lines = []

        def record_flush():
            flushed_lines.append(stdout.getvalue().splitlines()[-1])

        with redirect_stdout(stdout), patch.object(stdout, "flush", side_effect=record_flush):
            with self.reloadable_server(handler=handler) as (server, _):
                yield server, stdout, flushed_lines

    def project_tls(self, projected, generation, *, leaf="localhost", key=None, ca="trusted-ca"):
        target = projected / generation
        target.mkdir()
        for filename, fixture in (
            ("tls.crt", f"{leaf}.crt"), ("tls.key", f"{key or leaf}.key"), ("client-ca.crt", f"{ca}.crt"),
        ):
            (target / filename).write_bytes((self.root / fixture).read_bytes())
        (projected / "..next").symlink_to(generation, target_is_directory=True)
        (projected / "..next").replace(projected / "..data")

    def assert_serves_leaf(self, server, name):
        with closing(HTTPSConnection("localhost", server.server_port, context=self.context(), timeout=3)) as connection:
            connection.connect()
            served = connection.sock.getpeercert(binary_form=True)
            connection.request("GET", "/healthz")
            response = connection.getresponse()
            self.assertEqual(response.status, 200)
            response.read()
            expected = ssl.PEM_cert_to_DER_cert((self.root / f"{name}.crt").read_text())
            self.assertTrue(served == expected, f"expected serving leaf {name}")

    def test_reload_interval_defaults_and_rejects_invalid_values(self):
        environment = {
            "OK_OBSERVER_TLS_CERT_FILE": str(self.root / "localhost.crt"),
            "OK_OBSERVER_TLS_KEY_FILE": str(self.root / "localhost.key"),
            "OK_OBSERVER_TLS_CLIENT_CA_FILE": str(self.root / "trusted-ca.crt"),
            "OK_OBSERVER_TLS_CLIENT_IDENTITY": EXPECTED_IDENTITY,
        }
        name = "OK_OBSERVER_TLS_RELOAD_INTERVAL_SECONDS"
        self.assertEqual(TlsConfig.from_environment(environment).reload_interval_seconds, 60)
        self.assertEqual(TlsConfig.from_environment({**environment, name: "17"}).reload_interval_seconds, 17)
        for invalid in ("", "abc", "0", "-1", "1.5", "3601"):
            with self.subTest(invalid=invalid), self.assertRaisesRegex(ValueError, name):
                TlsConfig.from_environment({**environment, name: invalid})

    def test_reload_does_not_rebuild_an_unchanged_context(self):
        with self.reloadable_server() as (server, _), patch("app.server_tls_context") as build:
            server.reload_tls()
            build.assert_not_called()
            self.assert_serves_leaf(server, "localhost")

    def test_reload_watcher_swaps_leaf_without_dropping_an_open_connection(self):
        with self.reloadable_server() as (server, projected):
            with closing(HTTPSConnection("localhost", server.server_port, context=self.context("console-bff"), timeout=3)) as existing:
                existing.connect()
                self.assert_serves_leaf(server, "localhost")
                self.project_tls(projected, "renewal", leaf="renewed-server")
                # One timer tick followed by shutdown, without sleeping or polling the socket.
                stop = Mock(spec=threading.Event)
                stop.wait.side_effect = [False, True]
                server.watch_tls(stop)
                self.assertEqual([call.args for call in stop.wait.call_args_list], [(17,), (17,)])
                self.assert_serves_leaf(server, "renewed-server")
                existing.request("GET", QUERY_PATH)
                response = existing.getresponse()
                self.assertEqual(response.status, 200)
                response.read()

    def test_reload_keeps_old_leaf_for_broken_or_mismatched_keys_and_retries(self):
        with self.reloadable_server() as (server, projected):
            self.project_tls(projected, "mismatch", leaf="renewed-server", key="localhost")
            with self.assertLogs("app", level="WARNING"):
                server.reload_tls()
            self.assert_serves_leaf(server, "localhost")
            (projected / "tls.key").write_text("invalid-private-key-marker")
            with self.assertLogs("app", level="WARNING") as logs:
                server.reload_tls()
            self.assertIn("keeping the last good context", logs.output[0])
            self.assertNotIn("invalid-private-key-marker", logs.output[0])
            self.assert_serves_leaf(server, "localhost")
            (projected / "tls.key").write_bytes((self.root / "renewed-server.key").read_bytes())
            server.reload_tls()
            self.assert_serves_leaf(server, "renewed-server")

    def test_reload_watcher_survives_an_unexpected_error_and_reloads_later(self):
        import app as producer

        real_context = producer.server_tls_context
        with self.reloadable_server() as (server, projected):
            self.project_tls(projected, "renewal", leaf="renewed-server")
            stop = Mock(spec=threading.Event)
            stop.wait.side_effect = [False, False, True]
            stdout = io.StringIO()
            with patch("app.server_tls_context", side_effect=[TypeError("unexpected"), real_context(server.tls)]) as build, \
                    self.assertLogs("app", level="WARNING") as logs, redirect_stdout(stdout):
                server.watch_tls(stop)
            self.assertEqual(stop.wait.call_count, 3)
            self.assertEqual(build.call_count, 2)
            self.assertTrue(any("TypeError" in line for line in logs.output))
            self.assertNotIn("unexpected", " ".join(logs.output))
            self.assertIn("Producer TLS material reloaded.", stdout.getvalue())
            self.assert_serves_leaf(server, "renewed-server")

    def test_main_starts_the_tls_reload_watcher_for_the_serving_mode(self):
        import app as producer

        server = Mock()
        server.__enter__ = Mock(return_value=server)
        server.__exit__ = Mock(return_value=False)
        tls = Mock(expected_client_identity=EXPECTED_IDENTITY)
        with patch.dict("os.environ", {}, clear=False) as environment, \
                patch("app.ProducerConfig.from_environment"), patch("app.KubernetesApiClient.from_environment"), \
                patch("app.ObservedStateProducer"), patch("app.handler_for"), \
                patch("app.TlsConfig.from_environment", return_value=tls), \
                patch("app.ReloadingTlsServer", return_value=server), patch("app.Thread") as thread, \
                redirect_stdout(io.StringIO()):
            environment.pop("OK_OBSERVER_OUTBOUND_URL", None)
            producer.main()
        self.assertEqual(thread.call_args.kwargs["target"], server.watch_tls)
        thread.return_value.start.assert_called_once_with()
        thread.return_value.join.assert_called_once_with()
        server.serve_forever.assert_called_once_with()
        stop = thread.call_args.kwargs["args"][0]
        self.assertTrue(stop.is_set())

    def test_reload_keeps_old_leaf_when_client_ca_cannot_load(self):
        with self.reloadable_server() as (server, projected):
            self.project_tls(projected, "broken-ca", leaf="renewed-server")
            (projected / "client-ca.crt").write_text("invalid CA")
            with self.assertLogs("app", level="WARNING"):
                server.reload_tls()
            self.assert_serves_leaf(server, "localhost")
            self.assertEqual(self.request(QUERY_PATH, "console-bff", server=server)[0].status, 200)

    def test_tls_file_state_rejects_a_nonregular_file(self):
        with self.reloadable_server() as (server, projected):
            (projected / "tls.key").unlink()
            (projected / "tls.key").mkdir()
            with self.assertRaisesRegex(ValueError, "bounded regular file"):
                tls_file_state(server.tls)

    def test_reload_rejects_unbounded_files_that_openssl_can_load(self):
        with self.reloadable_server() as (server, projected):
            self.project_tls(projected, "large-ca", leaf="renewed-server")
            with (projected / "client-ca.crt").open("ab") as bundle:
                bundle.write(b"\n" * (64 * 1024))
            server_tls_context(server.tls)  # A valid CA with padding; OpenSSL itself does not reject the size.
            with self.assertLogs("app", level="WARNING"):
                server.reload_tls()
            self.assert_serves_leaf(server, "localhost")

    def test_reload_retries_if_projected_files_change_during_load(self):
        with self.reloadable_server() as (server, projected):
            self.project_tls(projected, "candidate", leaf="renewed-server")

            def build_then_rotate(tls):
                context = server_tls_context(tls)
                self.project_tls(projected, "later", leaf="renewed-server", ca="rogue-ca")
                return context

            with patch("app.server_tls_context", side_effect=build_then_rotate), self.assertLogs("app", level="WARNING"):
                server.reload_tls()
            self.assert_serves_leaf(server, "localhost")
            server.reload_tls()
            self.assert_serves_leaf(server, "renewed-server")
            self.assertEqual(self.request(QUERY_PATH, "renewed-client", server=server)[0].status, 200)

    def test_reload_replaces_client_ca_and_keeps_exact_uri_requirement(self):
        with self.reloadable_server() as (server, projected):
            self.assertEqual(self.request(QUERY_PATH, "console-bff", server=server)[0].status, 200)
            with self.assertRaises((ssl.SSLError, ConnectionError)):
                self.request(QUERY_PATH, "renewed-client", server=server)
            # Change only the CA path's contents; neither the leaf nor its key changes.
            (projected / "client-ca.crt").write_bytes((self.root / "rogue-ca.crt").read_bytes())
            server.reload_tls()
            for path in (QUERY_PATH, QUERY_V2_PATH):
                with self.subTest(path=path):
                    self.assertEqual(self.request(path, "renewed-client", server=server)[0].status, 200)
                    with self.assertRaises((ssl.SSLError, ConnectionError)):
                        self.request(path, "console-bff", server=server)
                    self.assertEqual(self.request(path, "renewed-multi-uri", server=server)[0].status, 403)
                    self.assertEqual(self.request(path, server=server)[0].status, 403)
            self.assertEqual(self.request("/healthz", server=server)[0].status, 200)

    def test_valid_console_identity_reaches_the_read_only_query(self):
        for path in (QUERY_PATH, QUERY_V2_PATH):
            with self.subTest(path=path):
                response, body = self.request(path, "console-bff")
                self.assertEqual(response.status, 200)
                self.assertEqual(body["kind"], "ConsoleObservedState")

    def test_authenticated_query_flushes_start_access_and_finish_in_order(self):
        for path in (QUERY_PATH, QUERY_V2_PATH):
            with self.subTest(path=path):
                with patch("app.monotonic", side_effect=[10.0, 10.125]), \
                        self.capture_request_logs() as (server, stdout, flushed_lines):
                    response, _ = self.request(path, "console-bff", server=server)
                self.assertEqual(response.status, 200)
                expected = [
                    HANDSHAKE_OK,
                    f"observed-state-producer query started path={path}",
                    f"observed-state-producer GET {path} 200",
                    f"observed-state-producer query finished path={path} status=200 duration_ms=125",
                ]
                self.assertEqual(stdout.getvalue().splitlines(), expected)
                self.assertEqual(flushed_lines, expected)

    def test_health_without_a_client_cert_has_no_handshake_or_query_stage_logs(self):
        with self.capture_request_logs() as (server, stdout, _):
            response, _ = self.request("/healthz", server=server)
        self.assertEqual(response.status, 200)
        self.assertEqual(stdout.getvalue().splitlines(), ["observed-state-producer GET /healthz 200"])

    def test_snapshot_error_finishes_with_service_unavailable(self):
        producer = Mock(spec=ObservedStateProducer)
        producer.snapshot.side_effect = RuntimeError("private snapshot details")
        handler = handler_for(producer, expected_client_identity=EXPECTED_IDENTITY)
        with self.capture_request_logs(handler=handler) as (server, stdout, _):
            response, _ = self.request(QUERY_PATH, "console-bff", server=server)
        self.assertEqual(response.status, 503)
        producer.snapshot.assert_called_once_with()
        self.assertRegex(stdout.getvalue().splitlines()[-1],
                         rf"^observed-state-producer query finished path={QUERY_PATH} status=503 duration_ms=\d+$")
        self.assertNotIn("private snapshot details", stdout.getvalue())

    def test_snapshot_exit_finishes_without_a_response_status(self):
        producer = Mock(spec=ObservedStateProducer)
        producer.snapshot.side_effect = SystemExit("private snapshot details")
        handler = handler_for(producer, expected_client_identity=EXPECTED_IDENTITY)
        with self.capture_request_logs(handler=handler) as (server, stdout, _):
            with self.assertRaises(RemoteDisconnected):
                self.request(QUERY_PATH, "console-bff", server=server)
        producer.snapshot.assert_called_once_with()
        self.assertRegex(stdout.getvalue().splitlines()[-1],
                         rf"^observed-state-producer query finished path={QUERY_PATH} status=- duration_ms=\d+$")
        self.assertNotIn("private snapshot details", stdout.getvalue())

    def test_query_stage_logs_use_only_allowlisted_paths_and_omit_query_strings(self):
        for path, label in (("/unknown", "other"), (QUERY_PATH, QUERY_PATH)):
            with self.subTest(path=path):
                with self.capture_request_logs() as (server, stdout, _):
                    response, _ = self.request(f"{path}?private=details", "console-bff", server=server)
                self.assertEqual(response.status, 404)
                lines = stdout.getvalue().splitlines()
                self.assertEqual(lines[:2], [HANDSHAKE_OK, f"observed-state-producer query started path={label}"])
                self.assertRegex(lines[-1],
                                 rf"^observed-state-producer query finished path={label} status=404 duration_ms=\d+$")
                self.assertNotIn("?private=details", stdout.getvalue())

    def test_expected_uri_with_dns_reaches_the_query(self):
        response, body = self.request(QUERY_PATH, "console-bff-with-dns")

        self.assertEqual(response.status, 200)
        self.assertEqual(body["kind"], "ConsoleObservedState")

    def test_expected_uri_with_directory_name_reaches_the_query(self):
        for path in (QUERY_PATH, QUERY_V2_PATH):
            with self.subTest(path=path):
                response, body = self.request(path, "console-bff-with-dirname")
                self.assertEqual(response.status, 200)
                self.assertEqual(body["kind"], "ConsoleObservedState")

    def test_multiple_uri_entries_are_denied_on_both_query_paths(self):
        for path in (QUERY_PATH, QUERY_V2_PATH):
            for identity in MULTI_URI_SANS:
                with self.subTest(path=path, identity=identity):
                    response, body = self.request(path, identity)
                    self.assertEqual(response.status, 403)
                    self.assertEqual(body, {"error": "workload_identity_required"})

    def test_absent_or_nonmatching_uri_is_denied(self):
        for path in (QUERY_PATH, QUERY_V2_PATH):
            for identity in NONMATCHING_SANS:
                with self.subTest(path=path, identity=identity):
                    response, body = self.request(path, identity)
                    self.assertEqual(response.status, 403)
                    self.assertEqual(body, {"error": "workload_identity_required"})

    def test_health_is_https_but_does_not_expose_or_require_identity(self):
        response, body = self.request("/healthz")

        self.assertEqual(response.status, 200)
        self.assertEqual(body, {"status": "ok"})

    def test_missing_identity_is_bounded_and_fail_closed(self):
        response, body = self.request(QUERY_PATH)

        self.assertEqual(response.status, 403)
        self.assertEqual(body, {"error": "workload_identity_required"})

    def test_a_trusted_but_different_workload_identity_is_denied(self):
        response, body = self.request(QUERY_PATH, "other-client")

        self.assertEqual(response.status, 403)
        self.assertEqual(body, {"error": "workload_identity_required"})

    def test_old_console_workload_identity_is_denied(self):
        response, body = self.request(QUERY_PATH, "old-console")

        self.assertEqual(response.status, 403)
        self.assertEqual(body, {"error": "workload_identity_required"})

    def test_untrusted_and_wrong_purpose_identity_fail_the_handshake(self):
        for identity in ("rogue-client", "wrong-purpose"):
            with self.subTest(identity=identity), self.assertRaises((ssl.SSLError, ConnectionError)):
                self.request(QUERY_PATH, identity)

    def test_untrusted_client_logs_only_safe_tls_metadata(self):
        stdout = io.StringIO()
        with redirect_stdout(stdout), self.reloadable_server() as (server, _):
            with self.assertRaises((ssl.SSLError, ConnectionError)):
                self.request(QUERY_PATH, "rogue-client", server=server)

        self.assertEqual(stdout.getvalue().splitlines(), [
            "observed-state-producer TLS handshake failed error=SSLCertVerificationError"
            " reason=CERTIFICATE_VERIFY_FAILED verify_code=20 peer_family=ipv4",
        ])

    def test_handshake_log_reports_suppressed_failures_after_ten_seconds(self):
        stdout = io.StringIO()
        clock = Mock(return_value=0.0)

        def handshake_lines():
            return [
                line for line in stdout.getvalue().splitlines()
                if line.startswith("observed-state-producer TLS handshake failed ")
            ]

        with redirect_stdout(stdout), self.reloadable_server(clock=clock) as (server, _):
            for now in (0.0, 1.0, 9.999):
                clock.return_value = now
                with self.assertRaises((ssl.SSLError, ConnectionError)):
                    self.request(QUERY_PATH, "rogue-client", server=server)
                # The accept thread must finish logging before it accepts this request.
                self.assertEqual(self.request("/healthz", server=server)[0].status, 200)
            lines = handshake_lines()
            self.assertEqual(len(lines), 1, lines)
            first_line = lines[0]
            self.assertTrue(first_line.endswith("peer_family=ipv4"))

            for now in (10.0, 20.0):
                clock.return_value = now
                with self.assertRaises((ssl.SSLError, ConnectionError)):
                    self.request(QUERY_PATH, "rogue-client", server=server)
                self.assertEqual(self.request("/healthz", server=server)[0].status, 200)

        self.assertEqual(handshake_lines(), [first_line, f"{first_line} suppressed=2", first_line])

    def test_successful_mtls_request_flushes_one_handshake_line(self):
        with self.capture_request_logs() as (server, stdout, flushed_lines):
            self.assertEqual(self.request(QUERY_PATH, "console-bff", server=server)[0].status, 200)
        for lines in (stdout.getvalue().splitlines(), flushed_lines):
            self.assertEqual([line for line in lines if "TLS handshake" in line], [HANDSHAKE_OK])

    def test_handshake_log_reports_suppressed_successes_after_ten_seconds(self):
        stdout = io.StringIO()
        clock = Mock(return_value=0.0)

        def success_lines():
            return [line for line in stdout.getvalue().splitlines() if line.startswith(HANDSHAKE_OK)]

        with redirect_stdout(stdout), self.reloadable_server(clock=clock) as (server, _):
            with self.assertRaises((ssl.SSLError, ConnectionError)):
                self.request(QUERY_PATH, "rogue-client", server=server)
            for now in (0.0, 1.0, 9.999):
                clock.return_value = now
                self.assertEqual(self.request("/healthz", "console-bff", server=server)[0].status, 200)
            self.assertEqual(success_lines(), [HANDSHAKE_OK])
            self.assertEqual(stdout.getvalue().count("TLS handshake failed"), 1)

            for now in (10.0, 20.0):
                clock.return_value = now
                self.assertEqual(self.request("/healthz", "console-bff", server=server)[0].status, 200)

        self.assertEqual(success_lines(), [HANDSHAKE_OK, f"{HANDSHAKE_OK} suppressed=2", HANDSHAKE_OK])

    def test_unavailable_handshake_stdout_preserves_the_connection(self):
        for write_error in (BrokenPipeError(), ValueError("closed stdout")):
            with self.subTest(write_error=write_error), self.reloadable_server() as (server, _):
                emit = print

                def print_with_error(message, **kwargs):
                    if message == HANDSHAKE_OK:
                        raise write_error
                    emit(message, **kwargs)

                with patch("builtins.print", side_effect=print_with_error) as logged:
                    self.assertEqual(self.request("/healthz", "console-bff", server=server)[0].status, 200)
                logged.assert_any_call(HANDSHAKE_OK, flush=True)

    def test_handshake_failure_sanitizes_fields_and_reraises(self):
        for exception, reason, code, host, expected_fields in (
            (ssl.SSLError, "BAD\nREASON", "20", "host.test:8443", "- verify_code=- peer_family=-"),
            (ssl.SSLError, "A" * 65, True, "fe80::1%eth0\nforged", "- verify_code=- peer_family=-"),
            (ssl.SSLError, 42, None, 2130706433, "- verify_code=- peer_family=-"),
            (ssl.SSLError, "lower_case", None, "::1", "- verify_code=- peer_family=ipv6"),
            (ssl.SSLError, "", None, "::1", "- verify_code=- peer_family=ipv6"),
            (OSError, "A" * 64, 0, "::1", f"{'A' * 64} verify_code=0 peer_family=ipv6"),
            (TypeError, "UNEXPECTED", None, "127.0.0.1", "- verify_code=- peer_family=ipv4"),
        ):
            with self.subTest(exception=exception, reason=reason, code=code, host=host):
                error = exception("/private/client.key")
                error.reason = reason
                error.verify_code = code
                error.verify_message = "private certificate details"
                request = Mock()
                address = (host, 8443)
                context = Mock()
                context.wrap_socket.side_effect = error
                stdout = io.StringIO()
                with ReloadingTlsServer(("127.0.0.1", 0), self.handler, self.server.tls) as server, \
                        patch("app.ThreadingHTTPServer.get_request", return_value=(request, address)), \
                        patch.object(server, "_tls_state", (None, context)), redirect_stdout(stdout), \
                        patch.object(stdout, "flush") as flush:
                    with self.assertRaises(exception) as caught:
                        server.get_request()
                self.assertIs(caught.exception, error)
                request.close.assert_called_once_with()
                flush.assert_called_once_with()
                self.assertEqual(stdout.getvalue().splitlines(), [
                    f"observed-state-producer TLS handshake failed error={exception.__name__} reason={expected_fields}",
                ])

    def test_unavailable_stdout_preserves_the_handshake_error(self):
        error = ssl.SSLError()
        context = Mock()
        context.wrap_socket.side_effect = error
        request = Mock()
        with ReloadingTlsServer(("127.0.0.1", 0), self.handler, self.server.tls, clock=lambda: 0.0) as server, \
                patch("app.ThreadingHTTPServer.get_request", return_value=(request, ("127.0.0.1", 8443))), \
                patch.object(server, "_tls_state", (None, context)):
            for write_error in (BrokenPipeError(), ValueError("closed stdout")):
                with self.subTest(write_error=write_error), patch("builtins.print", side_effect=write_error) as emit, \
                        self.assertRaises(ssl.SSLError) as caught:
                    server.get_request()
                emit.assert_called_once()
                self.assertIs(caught.exception, error)
        self.assertEqual(request.close.call_count, 2)


if __name__ == "__main__":
    unittest.main()
