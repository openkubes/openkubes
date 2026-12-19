import json
import ssl
import subprocess
import tempfile
import threading
import unittest
from datetime import datetime, timezone
from http.client import HTTPSConnection
from http.server import ThreadingHTTPServer
from pathlib import Path

from app import (
    QUERY_PATH,
    QUERY_V2_PATH,
    ObservedStateProducer,
    ProducerConfig,
    TlsConfig,
    client_identity_matches,
    handler_for,
    server_tls_context,
)
from test_app import claim, claim_list


NOW = datetime(2026, 8, 22, 9, 0, tzinfo=timezone.utc)
EXPECTED_IDENTITY = "spiffe://openkubes.io/ns/openkubes-console/sa/ok-console"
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
    issue_certificate(root, "rogue-client", "rogue-ca", "clientAuth")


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


class MutualTlsBoundaryTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temporary_directory = tempfile.TemporaryDirectory()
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
        cls.server = ThreadingHTTPServer(
            ("127.0.0.1", 0),
            handler_for(producer, expected_client_identity=EXPECTED_IDENTITY),
        )
        tls = TlsConfig(
            certificate_file=cls.root / "localhost.crt",
            private_key_file=cls.root / "localhost.key",
            client_ca_file=cls.root / "trusted-ca.crt",
            expected_client_identity=EXPECTED_IDENTITY,
        )
        cls.server.socket = server_tls_context(tls).wrap_socket(cls.server.socket, server_side=True)
        cls.thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.thread.start()

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()
        cls.thread.join(timeout=2)
        cls.temporary_directory.cleanup()

    def context(self, identity: str | None = None) -> ssl.SSLContext:
        context = ssl.create_default_context(cafile=self.root / "trusted-ca.crt")
        context.minimum_version = ssl.TLSVersion.TLSv1_2
        if identity:
            context.load_cert_chain(self.root / f"{identity}.crt", self.root / f"{identity}.key")
        return context

    def request(self, path: str, identity: str | None = None):
        connection = HTTPSConnection("localhost", self.server.server_port, context=self.context(identity), timeout=3)
        try:
            connection.request("GET", path)
            response = connection.getresponse()
            body = json.loads(response.read())
            return response, body
        finally:
            connection.close()

    def test_valid_console_identity_reaches_the_read_only_query(self):
        for path in (QUERY_PATH, QUERY_V2_PATH):
            with self.subTest(path=path):
                response, body = self.request(path, "console-bff")
                self.assertEqual(response.status, 200)
                self.assertEqual(body["kind"], "ConsoleObservedState")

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


if __name__ == "__main__":
    unittest.main()
