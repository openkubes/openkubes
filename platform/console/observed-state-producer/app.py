#!/usr/bin/env python3
"""Read-only OpenKubes observed-state producer for the Console BFF."""

from __future__ import annotations

import copy
import ipaddress
import json
import logging
import os
import re
import ssl
import socket
from contextlib import closing
from http.client import HTTPException, HTTPSConnection
from stat import S_ISREG
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Event, Lock, Thread, Timer
from time import monotonic, sleep
from typing import Any, Callable
from urllib.parse import quote, urlencode, urlsplit
from urllib.request import HTTPSHandler, HTTPRedirectHandler, Request, build_opener, urlopen

from synthetic_logs import HEADER as SYNTHETIC_LOG_HEADER, SyntheticLogTarget, observe_synthetic_log
from synthetic_memory import CLUSTER as MEMORY_CLUSTER, HEADER as MEMORY_HEADER, SyntheticMemoryTarget, observe_memory
from workload_inventory import SCHEMA as WORKLOAD_INVENTORY_SCHEMA, event_reader, inventory_scope, namespace_inventory, read_namespace, service_observation
import resource_inventory
import resource_usage
from virtual_machine_inventory import HEADER as VM_INVENTORY_HEADER, SCHEMA as VM_INVENTORY_SCHEMA, KubeVirtNotInstalled, configured_namespaces, observe_virtual_machines

QUERY_VERSION = "observed.openkubes.io/v0alpha1"
QUERY_KIND = "ConsoleObservedState"
QUERY_PATH = "/api/console-observed-state/v0alpha1"
QUERY_V2_VERSION = "observed.openkubes.io/v0alpha2"
QUERY_V2_PATH = "/api/console-observed-state/v0alpha2"
CLUSTER_IDENTITY_HEADER = "X-OpenKubes-Cluster-Identity"
CLUSTER_IDENTITY_SCHEMA = "openkubes.cluster-identity/v1"
KUBERNETES_UID = re.compile(r"[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}")
MAX_OWNERSHIP_FILE_BYTES = 64 * 1024
CLUSTER_API_VERSION = "cluster.x-k8s.io/v1beta2"
CLAIM_API_VERSION = "platform.openkubes.ai/v1alpha1"
CLAIM_KIND = "KubeVirtClusterClaim"
AGENT_CONTRACT_VERSION = "agents.openkubes.io/v1alpha1"
AGENT_DEPLOYMENT_KIND = "AgentDeployment"
AGENT_DIGEST = re.compile(r"^sha256:[a-f0-9]{64}$")
DNS_LABEL = re.compile(r"^[a-z0-9]([-a-z0-9]*[a-z0-9])?$")
MAX_TLS_FILE_BYTES = 64 * 1024
DEFAULT_TLS_RELOAD_INTERVAL_SECONDS = 60
MAX_CLUSTER_OBSERVATIONS_BYTES = 128 * 1024


def utc_now() -> datetime:
    return datetime.now(timezone.utc)


def isoformat(value: datetime) -> str:
    return value.astimezone(timezone.utc).isoformat().replace("+00:00", "Z")


def bounded_string(value: Any, fallback: str, maximum: int = 256) -> str:
    if not isinstance(value, str) or not value or len(value) > maximum:
        return fallback
    return value


RFC3339_TIMESTAMP = re.compile(
    r"(?P<year>[0-9]{4})-(?P<month>[0-9]{2})-(?P<day>[0-9]{2})T"
    r"(?P<hour>[0-9]{2}):(?P<minute>[0-9]{2}):(?P<second>[0-9]{2})"
    r"(?:\.(?P<fraction>[0-9]{1,6}))?"
    r"(?P<zone>Z|(?P<sign>[+-])(?P<offset_hour>[0-9]{2}):(?P<offset_minute>[0-9]{2}))"
)


def parse_observation_timestamp(value: str) -> datetime:
    match = RFC3339_TIMESTAMP.fullmatch(value)
    if match is None:
        raise ValueError("Invalid observation timestamp grammar.")
    parts = match.groupdict()
    offset_hour = int(parts["offset_hour"] or 0)
    offset_minute = int(parts["offset_minute"] or 0)
    if offset_hour > 14 or offset_minute > 59 or (offset_hour == 14 and offset_minute != 0):
        raise ValueError("Invalid observation timestamp offset.")
    offset = timedelta(hours=offset_hour, minutes=offset_minute)
    if parts["sign"] == "-":
        offset = -offset
    return datetime(
        *(int(parts[key]) for key in ("year", "month", "day", "hour", "minute", "second")),
        microsecond=int((parts["fraction"] or "").ljust(6, "0")),
        tzinfo=timezone(offset),
    )


def external_timestamp(value: Any, evaluated_at: str) -> str | None:
    if not isinstance(value, str):
        return None
    try:
        timestamp = parse_observation_timestamp(value)
    except ValueError:
        return None
    if timestamp - parse_observation_timestamp(evaluated_at) > timedelta(seconds=60):
        return None
    return value


def dropped_external_entry(name: Any, reason: str) -> None:
    safe_name = re.sub(r"[^a-zA-Z0-9_.-]", "?", name[:63]) if isinstance(name, str) else "unknown"
    print(f"external-observation-dropped name={safe_name} reason={reason}", flush=True)


def ready_condition(resource: dict[str, Any]) -> tuple[str, str | None]:
    conditions = resource.get("status", {}).get("conditions", [])
    if not isinstance(conditions, list):
        return "Unknown", None
    for condition in conditions:
        if not isinstance(condition, dict) or condition.get("type") != "Ready":
            continue
        status = condition.get("status")
        observed_at = condition.get("lastTransitionTime")
        if status == "True":
            return "Ready", observed_at if isinstance(observed_at, str) else None
        if status == "False":
            return "Pending", observed_at if isinstance(observed_at, str) else None
        return "Unknown", observed_at if isinstance(observed_at, str) else None
    return "Unknown", None


def configured_cluster_api(raw: str, source_mode: str) -> tuple[tuple[str, str, str], ...]:
    if len(raw) > 1024 or source_mode != "hosting-cluster":
        raise ValueError("Cluster API observations require a bounded hosting-cluster scope.")
    scope = json.loads(raw)
    if not isinstance(scope, dict):
        raise ValueError("Cluster API scopes must be keyed by namespace.")
    targets = []
    for namespace, resources in scope.items():
        if len(namespace) > 63 or not DNS_LABEL.fullmatch(namespace) or not isinstance(resources, dict) or not resources:
            raise ValueError("Invalid Cluster API namespace scope.")
        for name, uid in resources.items():
            if len(name) > 63 or not DNS_LABEL.fullmatch(name) or not isinstance(uid, str) or not KUBERNETES_UID.fullmatch(uid):
                raise ValueError("Cluster API observation requires a named Cluster and its UID.")
            targets.append((namespace, name, uid))
    if len(targets) > 3 or len({uid for _, _, uid in targets}) != len(targets):
        raise ValueError("Cluster API observations require at most three distinct resources.")
    return tuple(targets)


@dataclass(frozen=True)
class ProducerConfig:
    source_mode: str = "kubevirt-claims"
    namespace: str = "openkubes-system"
    environment_id: str = "openkubes-management"
    environment_name: str = "OpenKubes management plane"
    management_name: str = "ok-mgmt"
    management_provider: str = "OpenKubes"
    management_profile: str = "Management plane"
    management_region: str = "unknown"
    management_kubernetes_version: str = "unknown"
    hosting_name: str = "ok-shared"
    hosting_namespace: str = "openkubes-console"
    hosting_deployment: str = "ok-console"
    hosting_region: str = "unknown"
    hosting_profile: str = "Console hosting cluster"
    # "management": the observed hosting cluster is itself the OpenKubes management plane. The default
    # "workload" keeps a separately configured, unobserved management plane identity.
    hosting_role: str = "workload"
    cluster_identity_enabled: bool = False
    ownership_file: str = ""
    cluster_observations_file: str = ""
    workload_deployments: tuple[str, ...] = ()
    inventory_namespaces: dict[str, tuple[str, ...]] | None = None
    diagnostic_services: dict[str, tuple[str, ...]] | None = None
    vm_inventory_namespaces: tuple[str, ...] = ()
    resource_inventory: bool = False
    resource_usage: bool = False
    cluster_api_targets: tuple[tuple[str, str, str], ...] = ()
    synthetic_log_target: SyntheticLogTarget | None = None
    synthetic_memory_target: SyntheticMemoryTarget | None = None

    @classmethod
    def from_environment(cls, environment: dict[str, str] | os._Environ[str] = os.environ) -> "ProducerConfig":
        source_mode = environment.get("OK_OBSERVER_SOURCE_MODE", "kubevirt-claims")
        if source_mode not in {"kubevirt-claims", "hosting-cluster"}:
            raise ValueError("OK_OBSERVER_SOURCE_MODE must be kubevirt-claims or hosting-cluster.")
        namespace = environment.get("OK_OBSERVER_NAMESPACE", "openkubes-system")
        management_name = environment.get("OK_OBSERVER_MANAGEMENT_NAME", "ok-mgmt")
        hosting_name = environment.get("OK_OBSERVER_HOSTING_NAME", "ok-shared")
        hosting_namespace = environment.get("OK_OBSERVER_HOSTING_NAMESPACE", "openkubes-console")
        hosting_deployment = environment.get("OK_OBSERVER_HOSTING_DEPLOYMENT", "ok-console")
        workload_deployments = tuple(filter(None, environment.get("OK_OBSERVER_WORKLOAD_DEPLOYMENTS", "").split(",")))
        if len(workload_deployments) > 20 or len(set(workload_deployments)) != len(workload_deployments) or any(not DNS_LABEL.fullmatch(name) for name in workload_deployments):
            raise ValueError("Workload deployments must be at most 20 unique DNS labels.")
        for name, value in (
            ("OK_OBSERVER_NAMESPACE", namespace),
            ("OK_OBSERVER_MANAGEMENT_NAME", management_name),
            ("OK_OBSERVER_HOSTING_NAME", hosting_name),
            ("OK_OBSERVER_HOSTING_NAMESPACE", hosting_namespace),
            ("OK_OBSERVER_HOSTING_DEPLOYMENT", hosting_deployment),
        ):
            if not DNS_LABEL.fullmatch(value):
                raise ValueError(f"{name} must be a DNS label.")
        hosting_role = environment.get("OK_OBSERVER_HOSTING_ROLE", "workload")
        if hosting_role not in {"workload", "management"}:
            raise ValueError("OK_OBSERVER_HOSTING_ROLE must be workload or management.")
        if hosting_role == "management" and source_mode != "hosting-cluster":
            raise ValueError("The management hosting role requires hosting-cluster mode.")
        if hosting_role == "management" and "OK_OBSERVER_MANAGEMENT_NAME" in environment:
            raise ValueError("A management hosting cluster has no separate OK_OBSERVER_MANAGEMENT_NAME.")
        if hosting_role == "workload" and hosting_name == management_name:
            raise ValueError("The hosting cluster must be distinct from the management plane.")
        identity_enabled = environment.get("OK_OBSERVER_CLUSTER_IDENTITY_ENABLED", "false")
        if identity_enabled not in {"true", "false"} or (identity_enabled == "true" and source_mode != "hosting-cluster"):
            raise ValueError("Cluster identity requires hosting-cluster mode.")
        raw_inventory = environment.get("OK_OBSERVER_WORKLOAD_INVENTORY")
        if raw_inventory is not None and (source_mode != "hosting-cluster" or len(raw_inventory) > 2048):
            raise ValueError("Workload inventory requires a bounded hosting-cluster scope.")
        scopes = inventory_scope(json.loads(raw_inventory)) if raw_inventory is not None else None
        raw_services = environment.get("OK_OBSERVER_DIAGNOSTIC_SERVICES")
        services = None
        if raw_services is not None:
            if not scopes or len(raw_services) > 2048:
                raise ValueError("Diagnostic Services require bounded workload inventory.")
            services = inventory_scope(json.loads(raw_services))
            if not services.keys() <= scopes.keys():
                raise ValueError("Diagnostic Services must use opted-in inventory namespaces.")
        log_config = environment.get("OK_OBSERVER_SYNTHETIC_LOG_TARGET")
        log_target = None
        if log_config is not None:
            if len(log_config) > 1024 or not scopes or identity_enabled != "true":
                raise ValueError("Synthetic log evidence requires explicit inventory and cluster identity.")
            log_target = SyntheticLogTarget(**json.loads(log_config))
            if log_target.deployment not in scopes.get(log_target.namespace, ()):
                raise ValueError("Synthetic log target is outside the inventory.")
        memory_config = environment.get("OK_OBSERVER_SYNTHETIC_MEMORY_TARGET")
        memory_target = None
        if memory_config is not None:
            if len(memory_config) > 1024 or not scopes or identity_enabled != "true" or hosting_name != MEMORY_CLUSTER:
                raise ValueError("Synthetic memory requires the retained Kind fixture and explicit inventory.")
            memory_target = SyntheticMemoryTarget(**json.loads(memory_config))
            if memory_target.deployment not in scopes.get(memory_target.namespace, ()):
                raise ValueError("Synthetic memory target is outside the inventory.")
        cluster_api = environment.get("OK_OBSERVER_CLUSTER_API")
        resource_inventory_enabled = environment.get("OK_OBSERVER_RESOURCE_INVENTORY", "false")
        if resource_inventory_enabled not in {"true", "false"} or (resource_inventory_enabled == "true" and source_mode != "hosting-cluster"):
            raise ValueError("The resource inventory requires hosting-cluster mode.")
        resource_usage_enabled = environment.get("OK_OBSERVER_RESOURCE_USAGE", "false")
        if resource_usage_enabled not in {"true", "false"} or (resource_usage_enabled == "true" and resource_inventory_enabled != "true"):
            raise ValueError("Resource usage requires the resource inventory.")
        return cls(
            resource_inventory=resource_inventory_enabled == "true",
            resource_usage=resource_usage_enabled == "true",
            source_mode=source_mode,
            cluster_api_targets=configured_cluster_api(cluster_api, source_mode) if cluster_api else (),
            workload_deployments=workload_deployments,
            ownership_file=environment.get("OK_OBSERVER_OWNERSHIP_FILE", ""),
            cluster_observations_file=environment.get("OK_OBSERVER_CLUSTER_OBSERVATIONS_FILE", ""),
            namespace=namespace,
            environment_id=bounded_string(environment.get("OK_OBSERVER_ENVIRONMENT_ID"), "openkubes-management"),
            environment_name=bounded_string(environment.get("OK_OBSERVER_ENVIRONMENT_NAME"), "OpenKubes management plane"),
            management_name=management_name,
            management_provider=bounded_string(environment.get("OK_OBSERVER_MANAGEMENT_PROVIDER"), "OpenKubes"),
            management_profile=bounded_string(environment.get("OK_OBSERVER_MANAGEMENT_PROFILE"), "Management plane"),
            management_region=bounded_string(environment.get("OK_OBSERVER_MANAGEMENT_REGION"), "unknown"),
            management_kubernetes_version=bounded_string(environment.get("OK_OBSERVER_MANAGEMENT_KUBERNETES_VERSION"), "unknown"),
            hosting_name=hosting_name,
            hosting_namespace=hosting_namespace,
            hosting_deployment=hosting_deployment,
            hosting_region=bounded_string(environment.get("OK_OBSERVER_HOSTING_REGION"), "unknown"),
            hosting_profile=bounded_string(environment.get("OK_OBSERVER_HOSTING_PROFILE"), "Console hosting cluster"),
            hosting_role=hosting_role,
            cluster_identity_enabled=identity_enabled == "true",
            inventory_namespaces=scopes,
            diagnostic_services=services,
            synthetic_log_target=log_target,
            synthetic_memory_target=memory_target,
            vm_inventory_namespaces=configured_namespaces(environment.get("OK_OBSERVER_VM_INVENTORY_NAMESPACES"), source_mode),
        )


@dataclass(frozen=True)
class TlsConfig:
    certificate_file: Path
    private_key_file: Path
    client_ca_file: Path
    expected_client_identity: str
    reload_interval_seconds: int = DEFAULT_TLS_RELOAD_INTERVAL_SECONDS

    @classmethod
    def from_environment(cls, environment: dict[str, str] | os._Environ[str] = os.environ) -> "TlsConfig":
        values = {
            "OK_OBSERVER_TLS_CERT_FILE": environment.get("OK_OBSERVER_TLS_CERT_FILE", ""),
            "OK_OBSERVER_TLS_KEY_FILE": environment.get("OK_OBSERVER_TLS_KEY_FILE", ""),
            "OK_OBSERVER_TLS_CLIENT_CA_FILE": environment.get("OK_OBSERVER_TLS_CLIENT_CA_FILE", ""),
            "OK_OBSERVER_TLS_CLIENT_IDENTITY": environment.get("OK_OBSERVER_TLS_CLIENT_IDENTITY", ""),
        }
        missing = [name for name, value in values.items() if not value]
        if missing:
            raise ValueError(f"Missing required TLS file configuration: {', '.join(missing)}")
        identity = values.pop("OK_OBSERVER_TLS_CLIENT_IDENTITY")
        if not valid_client_identity(identity):
            raise ValueError(
                "OK_OBSERVER_TLS_CLIENT_IDENTITY must be a bounded SPIFFE URI or dns:<in-cluster service name>.svc."
            )
        paths = {name: Path(value) for name, value in values.items()}
        for name, path in paths.items():
            if not path.is_file():
                raise ValueError(f"{name} must reference a mounted regular file.")
            size = path.stat().st_size
            if size < 1 or size > MAX_TLS_FILE_BYTES:
                raise ValueError(f"{name} must contain between 1 and {MAX_TLS_FILE_BYTES} bytes.")
        try:
            reload_interval = int(environment.get("OK_OBSERVER_TLS_RELOAD_INTERVAL_SECONDS", str(DEFAULT_TLS_RELOAD_INTERVAL_SECONDS)))
        except ValueError:
            reload_interval = 0
        if not 1 <= reload_interval <= 3600:
            raise ValueError("OK_OBSERVER_TLS_RELOAD_INTERVAL_SECONDS must be an integer from 1 to 3600.")
        return cls(
            certificate_file=paths["OK_OBSERVER_TLS_CERT_FILE"],
            private_key_file=paths["OK_OBSERVER_TLS_KEY_FILE"],
            client_ca_file=paths["OK_OBSERVER_TLS_CLIENT_CA_FILE"],
            expected_client_identity=identity,
            reload_interval_seconds=reload_interval,
        )


def server_tls_context(config: TlsConfig) -> ssl.SSLContext:
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.minimum_version = ssl.TLSVersion.TLSv1_2
    context.load_cert_chain(certfile=config.certificate_file, keyfile=config.private_key_file)
    context.load_verify_locations(cafile=config.client_ca_file)
    # Health probes carry no identity. Query authorization is enforced in the
    # handler; any client certificate that is presented must chain to this CA.
    context.verify_mode = ssl.CERT_OPTIONAL
    return context


def tls_file_state(config: TlsConfig) -> tuple[tuple[int, int, int, int, int], ...]:
    files = []
    for path in (config.certificate_file, config.private_key_file, config.client_ca_file):
        info = path.stat()  # Follow projected-volume symlinks to detect an atomic ..data swap.
        if not S_ISREG(info.st_mode) or not 1 <= info.st_size <= MAX_TLS_FILE_BYTES:
            raise ValueError("TLS material must be a bounded regular file.")
        files.append((info.st_dev, info.st_ino, info.st_size, info.st_mtime_ns, info.st_ctime_ns))
    return tuple(files)


class ReloadingTlsServer(ThreadingHTTPServer):
    """Build TLS contexts off the accept path and publish only complete, validated snapshots."""

    def __init__(self, address, handler, tls: TlsConfig, *, clock: Callable[[], float] = monotonic) -> None:
        self.tls = tls
        self._tls_state = self._load_tls(tls_file_state(tls))
        self._handshake_clock = clock
        self._last_handshake_log = float("-inf")
        self._suppressed_handshakes = 0
        self._last_handshake_success_log = float("-inf")
        self._suppressed_handshake_successes = 0
        super().__init__(address, handler)

    def _load_tls(self, files):
        context = server_tls_context(self.tls)
        if tls_file_state(self.tls) != files:
            raise ValueError("TLS files changed during load.")
        return files, context

    def reload_tls(self) -> None:
        # Only the reload worker writes this snapshot. Accepted sockets retain their chosen context.
        try:
            files = tls_file_state(self.tls)
            if files != self._tls_state[0]:
                self._tls_state = self._load_tls(files)
                # Not logging.info: the entrypoint configures no handler, so INFO would never be shown.
                print("Producer TLS material reloaded.", flush=True)
        except Exception as error:  # noqa: BLE001 - one failed reload must never stop the watcher.
            # Exception details can include sensitive file information; log only the error class.
            logging.getLogger(__name__).warning(
                "Producer TLS reload failed; keeping the last good context (%s).", type(error).__name__,
            )

    def watch_tls(self, stop: Event) -> None:
        while not stop.wait(self.tls.reload_interval_seconds):
            self.reload_tls()

    def get_request(self):
        request, address = super().get_request()
        try:
            tls_request = self._tls_state[1].wrap_socket(request, server_side=True)
        except BaseException as error:
            request.close()
            try:
                self._log_handshake_failure(error, address)
            except (OSError, ValueError):
                # An unavailable stdout must not replace the handshake error.
                pass
            raise
        if tls_request.getpeercert():
            try:
                self._log_handshake_success()
            except (OSError, ValueError):
                # An unavailable stdout must not interrupt the accepted connection.
                pass
        return tls_request, address

    def _log_handshake_success(self) -> None:
        now = self._handshake_clock()
        if now - self._last_handshake_success_log < 10:
            self._suppressed_handshake_successes += 1
            return

        count = self._suppressed_handshake_successes
        suppressed = f" suppressed={count}" if count else ""
        print(f"observed-state-producer TLS handshake ok client_cert=yes{suppressed}", flush=True)
        self._last_handshake_success_log = now
        self._suppressed_handshake_successes = 0

    def _log_handshake_failure(self, error: BaseException, address) -> None:
        # Handshakes run on the accept thread, before requests reach workers.
        now = self._handshake_clock()
        if now - self._last_handshake_log < 10:
            self._suppressed_handshakes += 1
            return

        reason = getattr(error, "reason", None) if isinstance(error, OSError) else None
        if not isinstance(reason, str) or not re.fullmatch(r"[A-Z0-9_]{1,64}", reason):
            reason = "-"
        verify_code = getattr(error, "verify_code", None)
        if type(verify_code) is not int:
            verify_code = "-"

        host = address[0]
        peer_family = "-"
        if isinstance(host, str) and "%" not in host:  # Exclude IPv6 zone identifiers.
            try:
                peer_family = f"ipv{ipaddress.ip_address(host).version}"
            except ValueError:
                pass

        suppressed = f" suppressed={self._suppressed_handshakes}" if self._suppressed_handshakes else ""
        print(
            f"observed-state-producer TLS handshake failed error={type(error).__name__}"
            f" reason={reason} verify_code={verify_code} peer_family={peer_family}{suppressed}",
            flush=True,
        )
        self._last_handshake_log = now
        self._suppressed_handshakes = 0


def read_until(response: Any, limit: int, deadline: float) -> bytes:
    """At most `limit` bytes. The deadline is checked after every chunk; each chunk waits at most the socket timeout."""
    body = bytearray()
    while len(body) < limit:
        chunk = response.read1(min(65536, limit - len(body)))
        if not chunk:
            break
        body += chunk
        if monotonic() >= deadline:
            raise TimeoutError("The Kubernetes API response exceeds its deadline.")
    return bytes(body)


class KubernetesApiClient:
    """Minimal in-cluster, read-only client. The ServiceAccount token never leaves this class."""

    def __init__(
        self,
        host: str,
        port: int,
        token_file: str = "/var/run/secrets/kubernetes.io/serviceaccount/token",
        ca_file: str = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt",
        timeout_seconds: float = 5.0,
        opener: Callable[..., Any] = urlopen,
    ) -> None:
        if not host or not 1 <= port <= 65535:
            raise ValueError("A valid Kubernetes API host and port are required.")
        self.base_url = f"https://{host}:{port}"
        self.token_file = Path(token_file)
        self.context = ssl.create_default_context(cafile=ca_file)
        self.timeout_seconds = timeout_seconds
        self.opener = opener

    @classmethod
    def from_environment(cls, environment: dict[str, str] | os._Environ[str] = os.environ) -> "KubernetesApiClient":
        host = environment.get("KUBERNETES_SERVICE_HOST", "")
        try:
            port = int(environment.get("KUBERNETES_SERVICE_PORT_HTTPS", "443"))
            timeout = float(environment.get("OK_OBSERVER_API_TIMEOUT_SECONDS", "5"))
        except ValueError as error:
            raise ValueError("Kubernetes port and observer timeout must be numeric.") from error
        if timeout <= 0:
            raise ValueError("OK_OBSERVER_API_TIMEOUT_SECONDS must be positive.")
        return cls(host=host, port=port, timeout_seconds=timeout)

    def list_cluster_claims(self, namespace: str) -> dict[str, Any]:
        path = f"/apis/platform.openkubes.ai/v1alpha1/namespaces/{quote(namespace, safe='')}/kubevirtclusterclaims?limit=500"
        payload = self._get_json(path)
        if not isinstance(payload.get("items"), list):
            raise RuntimeError("The Kubernetes API returned an incompatible claim list.")
        return payload

    def read_hosting_cluster(self, namespace: str, deployment: str) -> dict[str, Any]:
        return {
            "version": self._get_json("/version"),
            "nodes": self._get_json("/api/v1/nodes?limit=500"),
            "deployment": self._get_json(
                f"/apis/apps/v1/namespaces/{quote(namespace, safe='')}/deployments/{quote(deployment, safe='')}"
            ),
        }

    def _get_json(self, path: str, *, timeout: float | None = None, max_bytes: int = 2 * 1024 * 1024,
                  deadline: float | None = None) -> dict[str, Any]:
        token = self.token_file.read_text(encoding="utf-8").strip()
        if not token:
            raise RuntimeError("The mounted ServiceAccount token is empty.")
        request = Request(
            f"{self.base_url}{path}",
            method="GET",
            headers={"Accept": "application/json", "Authorization": f"Bearer {token}"},
        )
        with self.opener(request, context=self.context, timeout=min(timeout, self.timeout_seconds) if timeout is not None else self.timeout_seconds) as response:
            if response.status != 200:
                raise RuntimeError("The Kubernetes API rejected the read-only observed-state query.")
            body = response.read(max_bytes + 1) if deadline is None else read_until(response, max_bytes + 1, deadline)
            if len(body) > max_bytes:
                raise RuntimeError("The Kubernetes API response exceeds the response limit.")
            payload = json.loads(body)
        if not isinstance(payload, dict):
            raise RuntimeError("The Kubernetes API returned an incompatible response.")
        return payload

    def read_synthetic_log(self, path: str, deadline: float, limit: int) -> bytes:
        # The API server negotiates the request before returning a text/plain stream.
        return self._read_synthetic_api(path, deadline, limit, "*/*", "text/plain")

    def read_synthetic_log_metadata(self, path: str, deadline: float) -> dict[str, Any]:
        limit = 128 * 1024
        body = self._read_synthetic_api(path, deadline, limit, "application/json", "application/json")
        if len(body) > limit:
            raise RuntimeError("Synthetic log metadata exceeds its bound.")
        result = json.loads(body)
        if not isinstance(result, dict):
            raise RuntimeError("Synthetic log metadata is invalid.")
        return result

    def _read_synthetic_api(self, path: str, deadline: float, limit: int,
                            accept: str, content_type: str) -> bytes:
        # Reuse the API identity and verified TLS. No redirects. Bound the complete
        # request/body exchange even if a peer trickles metadata or log bytes.
        address = urlsplit(self.base_url)
        if address.hostname != "127.0.0.1":
            raise ValueError("Synthetic log reads require the local Kind API loopback.")
        with self.token_file.open("rb") as source:
            token = source.read(16385)
        if len(token) > 16384:
            raise RuntimeError("Synthetic log source unavailable.")
        token = token.decode("ascii").strip()
        remaining = deadline - monotonic()
        if not token or remaining <= 0:
            raise RuntimeError("Synthetic log source unavailable.")
        # One numeric TCP endpoint avoids DNS. The socket timeout bounds the
        # connect, then a deadline timer interrupts the TLS and HTTP exchange.
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as raw:
            raw.settimeout(remaining)
            raw.connect(("127.0.0.1", address.port))
            with self.context.wrap_socket(raw, server_hostname="127.0.0.1", do_handshake_on_connect=False) as tls:
                remaining = deadline - monotonic()
                if remaining <= 0:
                    raise TimeoutError("Synthetic log budget exhausted.")

                def interrupt():
                    try:
                        tls.shutdown(socket.SHUT_RDWR)
                    except OSError:
                        pass

                timer = Timer(remaining, interrupt)
                timer.daemon = True
                timer.start()
                try:
                    tls.do_handshake()
                    with closing(HTTPSConnection("127.0.0.1", address.port)) as connection:
                        connection.sock = tls
                        connection.request("GET", path, headers={"Accept": accept, "Authorization": f"Bearer {token}"})
                        with connection.getresponse() as response:
                            if response.status != 200 or response.headers.get_content_type() != content_type:
                                raise RuntimeError("Synthetic log source unavailable.")
                            body = response.read(limit + 1)
                            if monotonic() >= deadline:
                                raise TimeoutError("Synthetic log budget exhausted.")
                            return body
                except HTTPException:
                    raise RuntimeError("Synthetic log source unavailable.") from None
                finally:
                    timer.cancel()
                    timer.join()

    def read_cluster_uid(self) -> str:
        payload = self._get_json("/api/v1/namespaces/kube-system")
        metadata = payload.get("metadata")
        if not isinstance(metadata, dict) or metadata.get("name") != "kube-system":
            raise ValueError("The Kubernetes API returned the wrong identity namespace.")
        uid = metadata.get("uid")
        if not isinstance(uid, str) or not KUBERNETES_UID.fullmatch(uid):
            raise ValueError("The Kubernetes API returned an invalid cluster UID.")
        return uid

    def read_cluster_api(self, namespace: str, name: str, timeout: float) -> dict[str, Any]:
        return self._get_json(
            f"/apis/{CLUSTER_API_VERSION}/namespaces/{quote(namespace, safe='')}/clusters/{quote(name, safe='')}",
            timeout=timeout,
        )

    def read_workload_deployment(self, namespace: str, name: str) -> dict[str, Any]:
        return self._get_json(f"/apis/apps/v1/namespaces/{quote(namespace, safe='')}/deployments/{quote(name, safe='')}")

    def get_inventory_collection(self, path: str, limit: int, *, timeout: float | None = None) -> dict[str, Any]:
        return self._get_json(f"{path}?limit={limit}", timeout=timeout)

    def list_resource_page(self, path: str, limit: int, token: str | None, *, timeout: float, max_bytes: int) -> dict[str, Any]:
        query = urlencode({"limit": limit, **({"continue": token} if token else {})})
        return self._get_json(f"{path}?{query}", timeout=timeout, max_bytes=max_bytes)

    def list_metrics(self, path: str, *, timeout: float, max_bytes: int) -> dict[str, Any]:
        # metrics-server is optional and may be slow: unlike the socket timeout, the deadline also ends a trickling response.
        return self._get_json(path, timeout=timeout, max_bytes=max_bytes, deadline=monotonic() + timeout)

    def get_service_endpoint_slices(self, path: str, name: str, *, timeout: float) -> dict[str, Any]:
        query = urlencode({"limit": 24, "labelSelector": f"kubernetes.io/service-name={name}"})
        return self._get_json(f"{path}?{query}", timeout=timeout)

    def read_inventory_service(self, path: str, *, timeout: float) -> dict[str, Any]:
        return self._get_json(path, timeout=timeout)

    def get_inventory_events(self, namespace: str, uid: str, limit: int, timeout: float) -> dict[str, Any]:
        query = urlencode({"limit": limit, "fieldSelector": f"involvedObject.uid={uid}"})
        return self._get_json(f"/api/v1/namespaces/{quote(namespace, safe='')}/events?{query}", timeout=timeout)


def claim_projection(resource: dict[str, Any], observed_at: str) -> tuple[dict[str, Any], dict[str, Any]]:
    metadata = resource.get("metadata", {})
    spec = resource.get("spec", {})
    name = bounded_string(metadata.get("name"), "unknown")
    if not DNS_LABEL.fullmatch(name):
        raise ValueError("A cluster claim has an invalid metadata.name.")
    resource_version = bounded_string(metadata.get("resourceVersion"), "unknown")
    readiness, _ = ready_condition(resource)
    evidence_id = f"ev-{name}-claim-readiness"
    version = bounded_string(spec.get("controlPlane", {}).get("kubernetesVersion"), "unknown")
    provider = bounded_string(spec.get("provider"), "unknown")
    region = bounded_string(spec.get("country"), "unknown")
    state_detail = {
        "Ready": "The OpenKubes cluster Claim reports Ready=True.",
        "Pending": "The OpenKubes cluster Claim reports Ready=False.",
        "Unknown": "The OpenKubes cluster Claim has no recognized Ready Condition.",
    }[readiness]
    cluster = {
        "id": f"cluster-{name}",
        "name": name,
        "role": "Workload cluster",
        "provider": provider,
        "profile": "KubeVirt cluster claim",
        "kubernetesVersion": version,
        "region": region,
        "readiness": readiness,
        "compatibility": "Supported",
        "contractVersion": CLAIM_API_VERSION,
        "revision": f"resourceVersion:{resource_version}",
        "evidenceId": evidence_id,
        "capabilities": [],
        "lifecycle": [
            {"label": "Declared", "state": "Ready", "detail": "The namespaced OpenKubes cluster Claim exists."},
            {"label": "Infrastructure", "state": readiness, "detail": state_detail},
            {"label": "Control plane", "state": "Unknown", "detail": "This source exposes no normative control-plane Condition."},
            {"label": "Capabilities", "state": "Unknown", "detail": "Capability observations are not available from this source."},
        ],
    }
    evidence = {
        "id": evidence_id,
        "title": f"{name} cluster Claim readiness",
        "type": "Observation",
        "outcome": readiness,
        "clusterId": f"cluster-{name}",
        "contract": f"{CLAIM_KIND}/{CLAIM_API_VERSION.split('/')[-1]}",
        "revision": f"resourceVersion:{resource_version}",
        "observedAt": observed_at,
        "source": "OpenKubes management-plane Kubernetes API",
        "summary": state_detail,
        "classification": "Current",
    }
    return cluster, evidence


def agent_deployment_projection(resources: list[dict[str, Any]], observed_at: str) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    """Project only complete, correlated AgentDeployment observations.

    This is deliberately a pure projection boundary. It does not infer a
    deployment from Pods or Agent definitions and rejects incomplete evidence.
    """
    deployments: list[dict[str, Any]] = []
    evidence: list[dict[str, Any]] = []
    for resource in resources:
        if not isinstance(resource, dict) or resource.get("apiVersion") != AGENT_CONTRACT_VERSION or resource.get("kind") != AGENT_DEPLOYMENT_KIND:
            raise ValueError("An observed AgentDeployment has an incompatible contract.")
        metadata = resource.get("metadata")
        spec = resource.get("spec")
        status = resource.get("status")
        if not isinstance(metadata, dict) or not isinstance(spec, dict) or not isinstance(status, dict):
            raise ValueError("An observed AgentDeployment must include metadata, spec and status.")
        name = bounded_string(metadata.get("name"), "")
        namespace = bounded_string(metadata.get("namespace"), "")
        if not name or not DNS_LABEL.fullmatch(name) or not namespace or not DNS_LABEL.fullmatch(namespace):
            raise ValueError("An observed AgentDeployment has an invalid identity.")
        agent_ref = spec.get("agentRef")
        if not isinstance(agent_ref, dict):
            raise ValueError("An observed AgentDeployment has no agentRef.")
        agent_name = bounded_string(agent_ref.get("name"), "")
        version = bounded_string(agent_ref.get("version"), "")
        digest = bounded_string(agent_ref.get("digest"), "")
        cluster = bounded_string(spec.get("clusterRef"), "")
        authority = bounded_string(spec.get("authority"), "")
        evidence_ref = bounded_string(status.get("evidenceRef"), "")
        readiness = status.get("readiness")
        if not all((agent_name, version, cluster, authority, evidence_ref)) or not AGENT_DIGEST.fullmatch(digest):
            raise ValueError("An observed AgentDeployment is missing immutable correlation data.")
        if readiness not in {"Ready", "Pending", "Unknown"}:
            raise ValueError("An observed AgentDeployment has an unsupported readiness.")
        deployment_id = f"agent-deployment-{namespace}-{name}"
        evidence_id = f"{evidence_ref}:{deployment_id}"
        deployments.append({
            "id": deployment_id,
            "name": name,
            "agentId": agent_name,
            "agentName": agent_name,
            "version": version,
            "cluster": cluster,
            "namespace": namespace,
            "readiness": readiness,
            "authority": authority,
            "evidenceId": evidence_id,
            "digest": digest,
        })
        evidence.append({
            "id": evidence_id,
            "title": f"{agent_name} deployment observation",
            "type": "Observation",
            "outcome": readiness,
            "clusterId": cluster,
            "contract": f"{AGENT_DEPLOYMENT_KIND}/{AGENT_CONTRACT_VERSION.split('/')[-1]}",
            "revision": bounded_string(metadata.get("resourceVersion"), "unknown"),
            "observedAt": observed_at,
            "source": "OpenKubes AgentDeployment producer",
            "summary": f"Observed immutable {agent_name} deployment evidence on {cluster}.",
            "classification": "Current",
        })
    deployments.sort(key=lambda item: item["id"])
    evidence.sort(key=lambda item: item["id"])
    return deployments, evidence


def build_observed_state(claim_list: dict[str, Any], config: ProducerConfig, now: Callable[[], datetime] = utc_now, *, read_started_at: str) -> dict[str, Any]:
    observed_at = isoformat(now())
    list_metadata = claim_list.get("metadata", {})
    source_revision = bounded_string(list_metadata.get("resourceVersion"), "unknown")
    items = claim_list.get("items")
    if not isinstance(items, list):
        raise ValueError("Claim list items must be an array.")

    workload_clusters: list[dict[str, Any]] = []
    evidence: list[dict[str, Any]] = []
    for item in items:
        if not isinstance(item, dict):
            raise ValueError("Every cluster Claim must be an object.")
        cluster, evidence_item = claim_projection(item, read_started_at)
        workload_clusters.append(cluster)
        evidence.append(evidence_item)
    names = [cluster["name"] for cluster in workload_clusters]
    if config.management_name in names or len(names) != len(set(names)):
        raise ValueError("Observed cluster identities must be unique and distinct from the management plane.")
    workload_clusters.sort(key=lambda cluster: cluster["name"])

    management_evidence_id = "ev-ok-mgmt-source-boundary"
    management_cluster = {
        "id": f"cluster-{config.management_name}",
        "name": config.management_name,
        "role": "Management plane",
        "provider": config.management_provider,
        "profile": config.management_profile,
        "kubernetesVersion": config.management_kubernetes_version,
        "region": config.management_region,
        "readiness": "Unknown",
        "compatibility": "Read only",
        "contractVersion": "unknown",
        "revision": f"claimListResourceVersion:{source_revision}",
        "evidenceId": management_evidence_id,
        "capabilities": [],
        "lifecycle": [
            {"label": "Declared", "state": "Unknown", "detail": "No normative Management Plane Contract is available from this source."},
            {"label": "Infrastructure", "state": "Unknown", "detail": "Infrastructure readiness is outside this source boundary."},
            {"label": "Control plane", "state": "Unknown", "detail": "API reachability is not converted into normative readiness."},
            {"label": "Capabilities", "state": "Unknown", "detail": "Capability observations are not available from this source."},
        ],
    }
    evidence.insert(0, {
        "id": management_evidence_id,
        "title": "Management plane observation boundary",
        "type": "Observation",
        "outcome": "Unknown",
        "clusterId": f"cluster-{config.management_name}",
        "contract": "Unavailable",
        "revision": f"claimListResourceVersion:{source_revision}",
        "observedAt": read_started_at,
        "source": "OpenKubes observed-state producer",
        "summary": "Management plane identity is configured, but this source has no normative readiness Contract.",
        "classification": "Current",
    })

    return {
        "apiVersion": QUERY_VERSION,
        "kind": QUERY_KIND,
        "metadata": {
            "observedAt": observed_at,
            "sourceRevision": f"kubevirtclusterclaims:{source_revision}",
            "partial": True,
        },
        "data": {
            "environment": {"id": config.environment_id, "displayName": config.environment_name},
            "metrics": {
                "capabilities": {"total": 0, "ready": 0, "pending": 0, "failed": 0, "unknown": 0},
                "workloadClaims": {"total": 0, "ready": 0, "pending": 0, "failed": 0, "unknown": 0},
                "openFindings": {"total": 0, "critical": 0},
            },
            "clusters": [management_cluster, *workload_clusters],
            "placements": [],
            "evidence": evidence,
        },
    }


def non_negative_integer(value: Any) -> int | None:
    if isinstance(value, bool) or not isinstance(value, int) or value < 0:
        return None
    return value


def node_readiness(nodes: dict[str, Any]) -> tuple[str, int, int, int]:
    items = nodes.get("items")
    if not isinstance(items, list) or len(items) > 500:
        raise ValueError("The Kubernetes Node list is incompatible or exceeds the item limit.")
    ready = 0
    not_ready = 0
    unknown = 0
    for node in items:
        if not isinstance(node, dict):
            raise ValueError("Every Kubernetes Node must be an object.")
        conditions = node.get("status", {}).get("conditions", [])
        ready_status = next(
            (
                condition.get("status")
                for condition in conditions
                if isinstance(condition, dict) and condition.get("type") == "Ready"
            ),
            None,
        ) if isinstance(conditions, list) else None
        if ready_status == "True":
            ready += 1
        elif ready_status == "False":
            not_ready += 1
        else:
            unknown += 1
    if not items or unknown:
        overall = "Unknown"
    elif not_ready:
        overall = "Pending"
    else:
        overall = "Ready"
    return overall, ready, not_ready, unknown


def deployment_readiness(deployment: dict[str, Any]) -> tuple[str, int | None, int | None]:
    metadata = deployment.get("metadata", {})
    spec = deployment.get("spec", {})
    status = deployment.get("status", {})
    if not all(isinstance(value, dict) for value in (metadata, spec, status)):
        raise ValueError("The Console Deployment response is incompatible.")
    generation = non_negative_integer(metadata.get("generation"))
    observed_generation = non_negative_integer(status.get("observedGeneration"))
    desired = non_negative_integer(spec.get("replicas", 1))
    available = non_negative_integer(status.get("availableReplicas", 0))
    if None in (generation, observed_generation, desired, available) or desired == 0:
        return "Unknown", desired, available
    if observed_generation >= generation and available >= desired:
        return "Ready", desired, available
    return "Pending", desired, available


def build_hosting_cluster_state(
    observation: dict[str, Any],
    config: ProducerConfig,
    now: Callable[[], datetime] = utc_now,
    *,
    read_started_at: str,
    workload_read_times: dict[str, str],
) -> dict[str, Any]:
    version = observation.get("version")
    nodes = observation.get("nodes")
    deployment = observation.get("deployment")
    if not all(isinstance(value, dict) for value in (version, nodes, deployment)):
        raise ValueError("The hosting-cluster observation is incomplete.")
    observed_at = isoformat(now())
    hosting_observed_at = read_started_at
    kubernetes_version = bounded_string(version.get("gitVersion"), "unknown", 64)
    node_state, ready_nodes, not_ready_nodes, unknown_nodes = node_readiness(nodes)
    console_state, desired_replicas, available_replicas = deployment_readiness(deployment)
    if "Pending" in {node_state, console_state}:
        hosting_state = "Pending"
    elif node_state == console_state == "Ready":
        hosting_state = "Ready"
    else:
        hosting_state = "Unknown"
    node_revision = bounded_string(nodes.get("metadata", {}).get("resourceVersion"), "unknown", 128)
    deployment_revision = bounded_string(deployment.get("metadata", {}).get("resourceVersion"), "unknown", 128)
    source_revision = f"kubernetes:{kubernetes_version};nodes:{node_revision};deployment:{deployment_revision}"
    hosting_evidence_id = f"ev-{config.hosting_name}-hosting-state"
    management_evidence_id = "ev-ok-mgmt-source-boundary"
    management_cluster = {
        "id": f"cluster-{config.management_name}",
        "name": config.management_name,
        "role": "Management plane",
        "provider": config.management_provider,
        "profile": config.management_profile,
        "kubernetesVersion": config.management_kubernetes_version,
        "region": config.management_region,
        "readiness": "Unknown",
        "compatibility": "Read only",
        "contractVersion": "unknown",
        "revision": "not-observed-by-hosting-source",
        "evidenceId": management_evidence_id,
        "capabilities": [],
        "lifecycle": [
            {"label": "Source boundary", "state": "Unknown", "detail": "The hosting-cluster source does not observe the OpenKubes management plane."},
            {"label": "Compositions", "state": "Unknown", "detail": "Composition state is outside this bounded Phase B1 source."},
        ],
    }
    # A management hosting cluster is the observed management plane: no separate, unobserved identity is reported.
    hosting_is_management = config.hosting_role == "management"
    hosting_cluster = {
        "id": f"cluster-{config.hosting_name}",
        "name": config.hosting_name,
        "role": "Management plane" if hosting_is_management else "Workload cluster",
        "provider": "Kubernetes",
        "profile": config.hosting_profile,
        "kubernetesVersion": kubernetes_version,
        "region": config.hosting_region,
        "readiness": hosting_state,
        "compatibility": "Read only",
        "contractVersion": "kubernetes.io/core+apps/v1",
        "revision": f"nodes:{node_revision};deployment:{deployment_revision}",
        "evidenceId": hosting_evidence_id,
        "capabilities": [],
        "lifecycle": [
            {"label": "Kubernetes API", "state": "Ready", "detail": "The bounded read-only Kubernetes API queries completed."},
            {"label": "Nodes", "state": node_state, "detail": f"Ready: {ready_nodes}; not ready: {not_ready_nodes}; unknown: {unknown_nodes}."},
            {"label": "Console workload", "state": console_state, "detail": f"Available replicas: {available_replicas if available_replicas is not None else 'unknown'} of {desired_replicas if desired_replicas is not None else 'unknown'}."},
            {"label": "OpenKubes Compositions", "state": "Unknown", "detail": "Composition and multi-cluster state are intentionally outside Phase B1."},
        ],
    }
    payload = {
        "apiVersion": QUERY_VERSION,
        "kind": QUERY_KIND,
        # Partial while a configured management plane remains outside this source's observation; set after the merge.
        "metadata": {"observedAt": observed_at, "sourceRevision": source_revision, "partial": not hosting_is_management},
        "data": {
            "environment": {"id": config.environment_id, "displayName": config.environment_name},
            "metrics": {
                "capabilities": {"total": 0, "ready": 0, "pending": 0, "failed": 0, "unknown": 0},
                "workloadClaims": {"total": 0, "ready": 0, "pending": 0, "failed": 0, "unknown": 0},
                "openFindings": {"total": 0, "critical": 0},
            },
            "clusters": [management_cluster, hosting_cluster],
            "placements": [],
            "evidence": [
                {
                    "id": management_evidence_id,
                    "title": "Management plane outside hosting source",
                    "type": "Observation",
                    "outcome": "Unknown",
                    "clusterId": f"cluster-{config.management_name}",
                    "contract": "Unavailable",
                    "revision": "not-observed-by-hosting-source",
                    "observedAt": hosting_observed_at,
                    "source": "OpenKubes hosting-cluster source boundary",
                    "summary": f"{config.management_name} identity is configured, but no management-plane or Composition state is observed in Phase B1.",
                    "classification": "Current",
                },
                {
                    "id": hosting_evidence_id,
                    "title": f"{config.hosting_name} hosting-cluster state",
                    "type": "Observation",
                    "outcome": hosting_state,
                    "clusterId": f"cluster-{config.hosting_name}",
                    "contract": "Kubernetes core/apps v1",
                    "revision": f"nodes:{node_revision};deployment:{deployment_revision}",
                    "observedAt": hosting_observed_at,
                    "source": "Bounded Kubernetes API projection",
                    "summary": f"Console hosting cluster: {ready_nodes} Ready Nodes; Console replicas {available_replicas if available_replicas is not None else 'unknown'}/{desired_replicas if desired_replicas is not None else 'unknown'} available.",
                    "classification": "Current",
                },
            ],
        },
    }
    for resource in observation.get("workloads", []):
        metadata = resource.get("metadata", {})
        name, namespace = metadata.get("name", ""), metadata.get("namespace", "")
        if name not in config.workload_deployments or namespace != config.hosting_namespace:
            raise ValueError("Workload identity is outside the configured observation scope.")
        state, desired, available = deployment_readiness(resource)
        identity = f"observed-deployment-{namespace}-{name}"
        evidence_id = f"ev-{identity}"
        revision = f"resourceVersion:{bounded_string(metadata.get('resourceVersion'), 'unknown')};replicas:{available}/{desired}"
        payload["data"]["placements"].append({
            "id": identity, "name": f"{namespace}/{name}",
            "targetCluster": config.hosting_name, "targetClusterId": f"cluster-{config.hosting_name}",
            "readiness": state, "evidenceId": evidence_id,
        })
        payload["data"]["evidence"].append({
            "id": evidence_id, "title": f"Deployment {namespace}/{name}",
            "type": "Observation", "outcome": state, "clusterId": f"cluster-{config.hosting_name}",
            "contract": "Deployment/apps/v1", "revision": revision, "observedAt": workload_read_times[name],
            "source": "Authenticated hosting-cluster Kubernetes API",
            "summary": f"Available replicas: {available}; desired replicas: {desired}.", "classification": "Current",
        })
    if hosting_is_management:
        payload["data"]["clusters"].remove(management_cluster)
        payload["data"]["evidence"] = [item for item in payload["data"]["evidence"] if item["id"] != management_evidence_id]
    # The hosting cluster is observed directly; an operator-produced entry never duplicates it.
    external_observations = [item for item in load_external_cluster_observations(
        config.cluster_observations_file, observed_at, allow_management=not hosting_is_management) if item["name"] != config.hosting_name]
    management_observation = None if hosting_is_management else next((item for item in external_observations if item["name"] == config.management_name), None)
    if management_observation is not None:
        management_cluster.update({
            key: management_observation[key]
            for key in ("provider", "kubernetesVersion", "region", "readiness", "revision", "evidenceId")
        })
        management_cluster["compatibility"] = "Read only"
        management_cluster["contractVersion"] = management_observation["contractVersion"]
        management_cluster["lifecycle"] = [
            {"label": "Kubernetes API", "state": "Ready", "detail": "The bounded read-only management-cluster observation completed."},
            *management_observation["lifecycle"],
            {"label": "Management capabilities", "state": "Unknown", "detail": "Management capabilities are not verified by this observation."},
        ]
        management_evidence_id = management_observation["evidenceId"]
        management_cluster["evidenceId"] = management_evidence_id
        payload["data"]["evidence"][0] = management_observation.pop("_evidence")
        external_observations = [item for item in external_observations if item["name"] != config.management_name]
    # Partial only while the management plane remains unobserved: a management hosting cluster observes itself, and a
    # valid external management observation supplies it. Unknown readiness inside an observation is not a gap.
    payload["metadata"]["partial"] = not hosting_is_management and management_observation is None
    payload["data"]["clusters"].extend(external_observations)
    for cluster in external_observations:
        payload["data"]["evidence"].append(cluster.pop("_evidence"))
    return payload


# The complete serialized observation must fit the smallest consumer limit: the Console's Outbound receiver accepts
# at most 1 MiB, its Pull reader 2 MiB. The budget covers the exact compact JSON body the producer sends.
SNAPSHOT_BUDGET_BYTES = 1024 * 1024
# The default resource inventory is only sent to Consoles that understand it (Outbound always, Pull on request).
# Those Consoles accept the larger body; everything else keeps fitting the legacy budget above.
RESOURCE_INVENTORY_BUDGET_BYTES = 4 * 1024 * 1024
# One cluster-wide collection serves every request within this window, bounding the Kubernetes API request rate.
RESOURCE_INVENTORY_TTL_SECONDS = 10.0
# The Console's Pull reader waits 5 s in total. Optional usage must be finished this long after the query started, so that
# fitting, serializing and sending the observation keep the rest.
RESOURCE_USAGE_FINISH_SECONDS = 3.5


def serialized_size(value: Any) -> int:
    return len(json.dumps(value, separators=(",", ":")).encode("utf-8"))


def fit_vm_inventory(snapshot: dict[str, Any], budget: int | None = None) -> None:
    """Drop trailing VM rows (namespace/name order) until the whole snapshot fits the budget and mark the
    inventory truncated. Deterministic: the same observation always yields the same rows."""
    budget = SNAPSHOT_BUDGET_BYTES if budget is None else budget
    inventory = snapshot["data"].get("virtualMachineInventory")
    if not inventory or inventory.get("status") != "observed" or serialized_size(snapshot) <= budget:
        return
    rows = inventory["virtualMachines"]
    inventory["truncated"] = True
    size = serialized_size(snapshot)
    while rows and size > budget:
        removed = rows.pop()
        size -= serialized_size(removed) + (1 if rows else 0)
    # Defensive exact check; the arithmetic above is exact for compact JSON.
    while rows and serialized_size(snapshot) > budget:
        rows.pop()


def load_external_cluster_observations(filename: str, observed_at: str, allow_management: bool = False) -> list[dict[str, Any]]:
    """Load bounded, operator-produced read-only cluster observations.

    This file contains observations, never credentials. Entries need strict RFC
    3339 timestamps with explicit offsets and at most six fractional digits.
    Invalid entries and times over 60 seconds in the future are omitted. Old
    timestamps are preserved verbatim; the consumer owns the freshness verdict.
    """
    if not filename:
        return []
    try:
        path = Path(filename)
        with path.open("rb") as source:
            body = source.read(MAX_CLUSTER_OBSERVATIONS_BYTES + 1)
        if len(body) > MAX_CLUSTER_OBSERVATIONS_BYTES:
            return []
        document = json.loads(body)
        entries = document.get("clusters") if isinstance(document, dict) else None
        if not isinstance(entries, list):
            return []
        result: list[dict[str, Any]] = []
        for entry in entries:
            if not isinstance(entry, dict):
                dropped_external_entry(None, "invalid-entry")
                continue
            name = entry.get("name")
            if not isinstance(name, str) or not DNS_LABEL.fullmatch(name) or name == "ok-shared" or (name == "ok-mgmt" and not allow_management):
                dropped_external_entry(name, "invalid-name")
                continue
            timestamp = external_timestamp(entry.get("observedAt"), observed_at)
            if timestamp is None:
                dropped_external_entry(name, "invalid-timestamp")
                continue
            readiness = entry.get("readiness")
            if not isinstance(readiness, str):
                dropped_external_entry(name, "invalid-readiness")
                continue
            if readiness not in {"Ready", "Pending", "Failed", "Unknown"}:
                readiness = "Unknown"
            version = bounded_string(entry.get("kubernetesVersion"), "unknown", 64)
            region = bounded_string(entry.get("region"), "unknown", 128)
            revision = bounded_string(entry.get("revision"), "external-observation", 128)
            profile = bounded_string(entry.get("profile"), "External workload cluster")
            role = "Infrastructure plane" if "infrastructure host" in profile.lower() else ("Management plane" if name == "ok-mgmt" else "Workload cluster")
            evidence_id = f"ev-{name}-external-observation"
            result.append({
                "id": f"cluster-{name}", "name": name, "role": role,
                "provider": bounded_string(entry.get("provider"), "Kubernetes"),
                "profile": profile,
                "kubernetesVersion": version, "region": region, "readiness": readiness,
                "compatibility": "Read only", "contractVersion": "kubernetes.io/core+apps/v1",
                "revision": revision, "evidenceId": evidence_id, "capabilities": [],
                "lifecycle": [{"label": "External observation", "state": readiness,
                               "detail": "Operator-provided read-only cluster observation."}],
                "_evidence": {"id": evidence_id, "title": f"{name} external cluster observation",
                              "type": "Observation", "outcome": readiness,
                              "clusterId": f"cluster-{name}", "contract": "Kubernetes core/apps v1",
                              "revision": revision, "observedAt": timestamp,
                              "source": "Operator-provided read-only observation bundle",
                              "summary": f"{name}: Kubernetes {version}; readiness {readiness}.", "classification": "Current"},
            })
        return result
    except (OSError, ValueError, RecursionError):
        return []


class OwnershipError(ValueError):
    def __init__(self, object_key: str) -> None:
        # Only canonical source keys belong in diagnostics, never map values or file text.
        self.object_key = re.sub(r"[^a-zA-Z0-9/_.-]", "?", object_key)[:256]
        super().__init__("An observed object has no valid operator allocation.")


def load_ownership_file(filename: str) -> dict[str, str] | None:
    try:
        path = Path(filename)
        if not filename or not path.is_file():
            return None
        with path.open("rb") as source:
            body = source.read(MAX_OWNERSHIP_FILE_BYTES + 1)
        if len(body) > MAX_OWNERSHIP_FILE_BYTES:
            return None
        allocation = json.loads(body)
        if not isinstance(allocation, dict) or set(allocation) != {"tenants"}:
            return None
        tenants = allocation["tenants"]
        if not isinstance(tenants, dict):
            return None
        for tenant in tenants.values():
            if bounded_string(tenant, "") == "" or not tenant.strip() or tenant != tenant.strip():
                return None
        return tenants
    except (OSError, ValueError, RecursionError):
        return None


def ownership_projection(
    payload: dict[str, Any], config: ProducerConfig, tenants: dict[str, str] | None,
) -> dict[str, Any]:
    result = copy.deepcopy(payload)
    result["apiVersion"] = QUERY_V2_VERSION
    data = result["data"]
    owners: dict[str, dict[str, str]] = {}
    buckets: dict[tuple[str, str], dict[str, Any]] = {}
    # Global metrics have no per-object owner. Copying a non-zero count into every bucket would show
    # each tenant the total of all tenants, so only all-zero or unavailable values may be bucketed.
    for category, values in data["metrics"].items():
        if any(value not in (0, None) for value in values.values()):
            raise OwnershipError(f"metrics/{category}")
    for cluster in data["clusters"]:
        cluster_id = cluster["id"]
        if config.hosting_role != "management" and cluster_id == f"cluster-{config.management_name}":
            object_key = f"management/{config.management_name}"
        elif config.source_mode == "hosting-cluster" and cluster_id == f"cluster-{config.hosting_name}":
            object_key = f"hosting/{config.hosting_name}"
        elif config.source_mode == "hosting-cluster" and cluster_id.startswith("cluster-"):
            name = cluster_id[len("cluster-"):]
            if not DNS_LABEL.fullmatch(name):
                raise OwnershipError(cluster_id)
            object_key = f"external/{name}"
        elif config.source_mode == "kubevirt-claims" and cluster_id.startswith("cluster-"):
            name = cluster_id[len("cluster-"):]
            if not DNS_LABEL.fullmatch(name):
                raise OwnershipError(cluster_id)
            object_key = f"claim/{config.namespace}/{name}"
        else:
            raise OwnershipError(cluster_id)
        tenant = tenants.get(object_key) if tenants is not None else None
        if bounded_string(tenant, "") == "" or not tenant.strip() or tenant != tenant.strip():
            raise OwnershipError(object_key)
        if cluster_id in owners:
            raise OwnershipError(object_key)
        owner = {"environmentId": data.get("environment", {}).get("id", config.environment_id), "tenantId": tenant}
        owners[cluster_id] = owner
        cluster["ownership"] = owner.copy()
        for capability in cluster["capabilities"]:
            capability["ownership"] = owner.copy()
        ownership_tuple = (owner["environmentId"], owner["tenantId"])
        if ownership_tuple not in buckets:
            # Both sources expose only empty, partial metric projections. Preserve
            # that coverage boundary, including any unavailable (None) values.
            buckets[ownership_tuple] = {"ownership": owner.copy(), **copy.deepcopy(data["metrics"])}
    for evidence in data["evidence"]:
        cluster_id = evidence["clusterId"]
        if cluster_id not in owners:
            raise OwnershipError(cluster_id)
        evidence["ownership"] = owners[cluster_id].copy()
    for placement in data["placements"]:
        cluster_id = placement.get("targetClusterId", "missing-targetClusterId")
        if cluster_id not in owners:
            raise OwnershipError(cluster_id)
        placement["ownership"] = owners[cluster_id].copy()
    data["metrics"] = list(buckets.values())
    return result


def cluster_api_observation(
    resource: dict[str, Any], namespace: str, name: str, uid: str, observed_at: str,
) -> dict[str, Any]:
    metadata = resource["metadata"]
    generation = metadata["generation"]
    revision = metadata["resourceVersion"]
    if (
        resource.get("kind") != "Cluster" or resource.get("apiVersion") != CLUSTER_API_VERSION
        or (metadata.get("namespace"), metadata.get("name"), metadata.get("uid")) != (namespace, name, uid)
        or type(generation) is not int or not 1 <= generation <= 2**53 - 1
        or not isinstance(revision, str) or not re.fullmatch(r"[0-9]{1,24}", revision)
    ):
        raise ValueError("Cluster API response does not match the authorized Cluster.")
    conditions = [
        item for item in resource.get("status", {}).get("conditions", [])
        if isinstance(item, dict) and item.get("type") == "Available"
    ]
    available = "Unknown"
    if (
        len(conditions) == 1 and conditions[0].get("observedGeneration") == generation
        and not metadata.get("deletionTimestamp") and resource.get("spec", {}).get("paused") is not True
        and conditions[0].get("status") in ("True", "False")
    ):
        available = conditions[0]["status"]
    return {
        "namespace": namespace, "name": name, "uid": uid, "generation": generation,
        "resourceVersion": revision, "observedAt": observed_at, "available": available,
    }


class ObservedStateProducer:
    def __init__(self, client: KubernetesApiClient, config: ProducerConfig, now: Callable[[], datetime] = utc_now) -> None:
        self.client = client
        self.config = config
        self.now = now
        self.tenants = load_ownership_file(config.ownership_file)
        self._resource_inventory_lock = Lock()
        self._usage = resource_usage.Collector(client, now) if config.resource_usage else None
        self._resource_inventory: tuple[float, tuple[dict[str, Any], tuple[dict[str, Any], dict[str, Any]] | None]] | None = None

    def resource_inventory(self, query_started: float) -> tuple[dict[str, Any], tuple[dict[str, Any], dict[str, Any]] | None]:
        """The inventory and, when enabled, the usage read right after it (kept apart until the inventory is fitted)."""
        with self._resource_inventory_lock:
            cached = self._resource_inventory
            if cached is None or monotonic() - cached[0] >= RESOURCE_INVENTORY_TTL_SECONDS:
                observed_at = isoformat(self.now())
                started = monotonic()
                inventory = resource_inventory.observe(self.client, f"cluster-{self.config.hosting_name}", observed_at)
                # Last, in the time that is left: every kind is already collected when metrics-server is asked.
                usage = self._usage.read(inventory, query_started + RESOURCE_USAGE_FINISH_SECONDS) if self._usage else None
                cached = (started, (inventory, usage))
                self._resource_inventory = cached
            return copy.deepcopy(cached[1])

    def snapshot_v2(
        self, *, include_inventory: bool = False, include_vm_inventory: bool = False, include_cluster_identity: bool = False,
        include_synthetic_log: bool = False, include_synthetic_memory: bool = False, include_resource_inventory: bool = False,
    ) -> dict[str, Any]:
        query_started = monotonic() if self._usage else 0.0
        snapshot = ownership_projection(self.snapshot(), self.config, self.tenants)
        if include_cluster_identity:
            snapshot["data"]["clusterIdentity"] = {
                "schema": CLUSTER_IDENTITY_SCHEMA, "kubeSystemUid": self.client.read_cluster_uid(),
            }
        if self.config.cluster_api_targets and include_cluster_identity:
            observations = []
            deadline = monotonic() + 0.6
            for namespace, name, uid in self.config.cluster_api_targets:
                remaining = deadline - monotonic()
                if remaining <= 0:
                    break
                try:
                    started_at = isoformat(self.now())
                    resource = self.client.read_cluster_api(namespace, name, remaining)
                    observations.append(cluster_api_observation(resource, namespace, name, uid, started_at))
                except Exception:
                    # An optional authority read must not interrupt the cluster's own observation.
                    print("observed-state-producer Cluster API observation unavailable", flush=True)
            snapshot["data"]["clusterApiLifecycle"] = observations
        scopes = self.config.inventory_namespaces
        if include_inventory and scopes:
            inventory = {
                "schema": WORKLOAD_INVENTORY_SCHEMA, "clusterId": f"cluster-{self.config.hosting_name}",
                "status": "unavailable",
            }
            try:
                start = self.now()
                read_events = event_reader(self.client, parse_observation_timestamp)
                deployments = [
                    item
                    for namespace, names in scopes.items()
                    for item in namespace_inventory(
                        read_namespace(self.client, namespace, names), namespace,
                        deployment_readiness, ready_condition, read_events,
                    )
                ]
                inventory.update(status="observed", observedAt=isoformat(start), deployments=deployments)
            except Exception:
                # Preserve the independently collected cluster projection without claiming an empty inventory.
                print("observed-state-producer workload inventory unavailable", flush=True)
            if self.config.diagnostic_services:
                services = []
                deadline = monotonic() + 1
                for namespace, names in self.config.diagnostic_services.items():
                    for name in names:
                        try:
                            services.append({"status": "observed", "observedAt": isoformat(self.now()),
                                             **service_observation(self.client, namespace, name, deadline=deadline)})
                        except (OSError, ValueError, RuntimeError):
                            services.append({"status": "unavailable", "namespace": namespace, "name": name})
                inventory["services"] = services
            snapshot["data"]["workloadInventory"] = inventory
            if include_synthetic_log and include_cluster_identity and self.config.synthetic_log_target:
                cluster_uid = snapshot["data"]["clusterIdentity"]["kubeSystemUid"]
                snapshot["data"]["workloadLog"] = observe_synthetic_log(
                    self.client, self.config.synthetic_log_target, inventory, cluster_uid,
                    self.now, parse_observation_timestamp, isoformat,
                )
            if (include_synthetic_memory and include_cluster_identity and self.config.synthetic_memory_target
                    and self.config.hosting_name == MEMORY_CLUSTER):
                cluster_uid = snapshot["data"]["clusterIdentity"]["kubeSystemUid"]
                snapshot["data"]["workloadMemory"] = observe_memory(
                    self.client, self.config.synthetic_memory_target, inventory, cluster_uid,
                    self.now, parse_observation_timestamp, isoformat,
                )
        if include_vm_inventory and self.config.vm_inventory_namespaces:
            cluster_id = f"cluster-{self.config.hosting_name}"
            if any(cluster["id"] == cluster_id for cluster in snapshot["data"]["clusters"]):
                vms = {"schema": VM_INVENTORY_SCHEMA, "clusterId": cluster_id, "status": "unavailable"}
                installed = True
                try:
                    start = self.now()
                    rows, truncated = observe_virtual_machines(self.client, self.config.vm_inventory_namespaces)
                    vms.update(status="observed", observedAt=isoformat(start), virtualMachines=rows)
                    if truncated:
                        vms["truncated"] = True
                except KubeVirtNotInstalled:
                    # Nothing to inventory: the field stays absent, exactly as without configuration.
                    installed = False
                except Exception:
                    print("observed-state-producer virtual machine inventory unavailable", flush=True)
                if installed:
                    snapshot["data"]["virtualMachineInventory"] = vms
                    fit_vm_inventory(snapshot)
        if include_resource_inventory and self.config.resource_inventory:
            usage = None
            try:
                snapshot["data"]["resourceInventory"], usage = self.resource_inventory(query_started)
            except Exception:
                print("observed-state-producer resource inventory unavailable", flush=True)
                snapshot["data"]["resourceInventory"] = {
                    "schema": resource_inventory.SCHEMA, "clusterId": f"cluster-{self.config.hosting_name}",
                    "observedAt": isoformat(self.now()), "status": "unavailable", "kinds": {},
                }
            resource_inventory.fit(snapshot, RESOURCE_INVENTORY_BUDGET_BYTES, serialized_size)
            if usage is not None:
                resource_usage.attach(snapshot, *usage, RESOURCE_INVENTORY_BUDGET_BYTES, serialized_size)
        return snapshot

    def snapshot(self) -> dict[str, Any]:
        read_started_at = isoformat(self.now())
        if self.config.source_mode == "hosting-cluster":
            observation = self.client.read_hosting_cluster(
                self.config.hosting_namespace,
                self.config.hosting_deployment,
            )
            observation["workloads"] = []
            workload_read_times = {}
            for name in self.config.workload_deployments:
                workload_read_times[name] = isoformat(self.now())
                observation["workloads"].append(
                    self.client.read_workload_deployment(self.config.hosting_namespace, name)
                )
            return build_hosting_cluster_state(
                observation, self.config, self.now,
                read_started_at=read_started_at, workload_read_times=workload_read_times,
            )
        claims = self.client.list_cluster_claims(self.config.namespace)
        return build_observed_state(claims, self.config, self.now, read_started_at=read_started_at)


# Local per-installation identity (Console chart, same cluster): "dns:<name>.svc". The Console chart generates a
# dedicated CA per installation and mounts it as this Producer's only client CA, so the name is meaningful only
# within that installation. Scoped to in-cluster Service names; SPIFFE URIs remain the identity for remote clusters
# and external PKI and are matched exactly as before.
LOCAL_IDENTITY_PREFIX = "dns:"
LOCAL_IDENTITY_NAME = re.compile(r"^(?=.{1,253}$)[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*\.svc$")


def valid_client_identity(identity: str) -> bool:
    if identity.startswith(LOCAL_IDENTITY_PREFIX):
        return bool(LOCAL_IDENTITY_NAME.match(identity[len(LOCAL_IDENTITY_PREFIX):]))
    return identity.startswith("spiffe://") and len(identity) <= 512


def client_identity_matches(peer_certificate: dict[str, Any], expected: str | None) -> bool:
    entries = peer_certificate.get("subjectAltName")
    if not isinstance(entries, tuple):
        return False

    uri_identities = []
    dns_identities = []
    for entry in entries:
        if not isinstance(entry, tuple) or len(entry) != 2:
            return False
        kind, value = entry
        if not isinstance(kind, str):
            return False
        if kind not in ("URI", "DNS"):
            continue
        if not isinstance(value, str):
            return False
        (uri_identities if kind == "URI" else dns_identities).append(value)
    if isinstance(expected, str) and expected.startswith(LOCAL_IDENTITY_PREFIX):
        # Exactly one DNS name and no URI: a SPIFFE workload certificate never satisfies the local identity.
        return not uri_identities and dns_identities == [expected[len(LOCAL_IDENTITY_PREFIX):]]
    return uri_identities == [expected]


def handler_for(
    producer: ObservedStateProducer,
    require_client_identity: bool = True,
    expected_client_identity: str | None = None,
    health_only: bool = False,
) -> type[BaseHTTPRequestHandler]:
    if require_client_identity and not expected_client_identity:
        raise ValueError("An expected client workload identity is required.")

    class Handler(BaseHTTPRequestHandler):
        def send_json(self, status: int, payload: dict[str, Any]) -> None:
            body = json.dumps(payload, separators=(",", ":")).encode("utf-8")
            self.send_response(status)
            version = QUERY_V2_VERSION if self.path == QUERY_V2_PATH else QUERY_VERSION
            self.send_header("Content-Type", f'application/json; profile="{version}"')
            self.send_header("Cache-Control", "no-store")
            self.send_header("X-Content-Type-Options", "nosniff")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self._query_status = status
            self.wfile.write(body)

        def do_GET(self) -> None:  # noqa: N802
            if self.path == "/healthz":
                self.send_json(200, {"status": "ok"})
                return

            started = monotonic()
            path = self.path.partition("?")[0]
            log_path = path if path in {QUERY_PATH, QUERY_V2_PATH} else "other"
            self._query_status = "-"
            print(f"observed-state-producer query started path={log_path}", flush=True)
            try:
                self.serve_query()
            finally:
                duration_ms = int((monotonic() - started) * 1000)
                print(
                    f"observed-state-producer query finished path={log_path}"
                    f" status={self._query_status} duration_ms={duration_ms}",
                    flush=True,
                )

        def serve_query(self) -> None:
            if health_only or self.path not in {QUERY_PATH, QUERY_V2_PATH}:
                self.send_json(404, {"error": "not_found"})
                return
            peer_certificate = getattr(self.connection, "getpeercert", lambda: None)() or {}
            if require_client_identity and not client_identity_matches(peer_certificate, expected_client_identity):
                self.send_json(403, {"error": "workload_identity_required"})
                return
            cluster_identity = self.headers.get_all(CLUSTER_IDENTITY_HEADER, [])
            if cluster_identity and (cluster_identity != ["v1"] or self.path != QUERY_V2_PATH or not producer.config.cluster_identity_enabled):
                self.send_json(400, {"error": "cluster_identity_unavailable"})
                return
            try:
                options = {"include_cluster_identity": True} if cluster_identity else {}
                if self.headers.get("X-OpenKubes-Workload-Inventory") == "v1":
                    options["include_inventory"] = True
                log_uid = self.headers.get_all(SYNTHETIC_LOG_HEADER, [])
                if log_uid:
                    target = producer.config.synthetic_log_target
                    if (not require_client_identity or not options.get("include_inventory")
                            or not options.get("include_cluster_identity") or target is None
                            or log_uid != [target.deployment_uid]):
                        self.send_json(400, {"error": "synthetic_log_unavailable"})
                        return
                    options["include_synthetic_log"] = True
                memory_uid = self.headers.get_all(MEMORY_HEADER, [])
                if memory_uid:
                    target = producer.config.synthetic_memory_target
                    if (not require_client_identity or not options.get("include_inventory")
                            or not options.get("include_cluster_identity") or target is None
                            or producer.config.hosting_name != MEMORY_CLUSTER
                            or memory_uid != [target.deployment_uid]):
                        self.send_json(400, {"error": "synthetic_memory_unavailable"})
                        return
                    options["include_synthetic_memory"] = True
                if self.headers.get(VM_INVENTORY_HEADER) == "v1":
                    options["include_vm_inventory"] = True
                if self.headers.get(resource_inventory.HEADER) == "v1":
                    options["include_resource_inventory"] = True
                payload = producer.snapshot_v2(**options) if self.path == QUERY_V2_PATH else producer.snapshot()
                self.send_json(200, payload)
            except OwnershipError as error:
                print(f"observed-state-producer ownership unavailable key={error.object_key}", flush=True)
                self.send_json(503, {"error": "source_unavailable", "retryable": True})
            except Exception as error:
                # Keep the client response deliberately generic, but leave a
                # bounded type-only diagnostic for operators. Never print the
                # exception text because it may contain source or credential data.
                print(f"observed-state-producer source unavailable error={type(error).__name__}", flush=True)
                self.send_json(503, {"error": "source_unavailable", "retryable": True})

        def do_POST(self) -> None:  # noqa: N802
            self.send_json(405, {"error": "method_not_allowed"})

        def log_message(self, format: str, *args: Any) -> None:
            path = self.path.partition("?")[0]
            print(f"observed-state-producer {self.command} {path} {args[1] if len(args) > 1 else '-'}", flush=True)

    return Handler


def outbound_publisher(url: str, producer: ObservedStateProducer) -> Callable[[], None]:
    target = urlsplit(url)
    if target.scheme != "https" or not target.hostname or target.username is not None or not target.path or target.query or target.fragment:
        raise ValueError("An exact HTTPS observation receiver is required.")
    if not producer.config.cluster_identity_enabled:
        raise ValueError("Outbound observation requires cluster identity.")
    context = ssl.create_default_context(cafile=os.environ["OK_OBSERVER_RECEIVER_CA_FILE"])
    context.minimum_version = ssl.TLSVersion.TLSv1_3
    context.load_cert_chain(os.environ["OK_OBSERVER_TLS_CERT_FILE"], os.environ["OK_OBSERVER_TLS_KEY_FILE"])

    class NoRedirect(HTTPRedirectHandler):
        def redirect_request(self, *args: Any, **kwargs: Any) -> None:
            return None

    opener = build_opener(HTTPSHandler(context=context), NoRedirect())

    def publish() -> None:
        delay = 15
        while True:
            sleep(delay)
            try:
                snapshot = producer.snapshot_v2(include_inventory=True, include_vm_inventory=True, include_cluster_identity=True,
                                                include_resource_inventory=True)
                body = json.dumps(snapshot, separators=(",", ":")).encode("utf-8")
                if len(body) > RESOURCE_INVENTORY_BUDGET_BYTES:
                    raise ValueError("Observation exceeds the transport limit.")
                request = Request(url, data=body, headers={"Content-Type": f'application/json; profile="{QUERY_V2_VERSION}"'}, method="POST")
                with opener.open(request, timeout=6) as response:
                    if response.status != 204:
                        raise ValueError("Observation was not accepted.")
                delay = 15
            except Exception as error:
                print(f"observed-state-producer outbound observation unavailable error={type(error).__name__}", flush=True)
                delay = min(delay * 2, 60)

    return publish


def main() -> None:
    config = ProducerConfig.from_environment()
    client = KubernetesApiClient.from_environment()
    producer = ObservedStateProducer(client, config)
    host = os.environ.get("OK_OBSERVER_HOST", "0.0.0.0")
    port = int(os.environ.get("OK_OBSERVER_PORT", "8443"))
    outbound_url = os.environ.get("OK_OBSERVER_OUTBOUND_URL")
    if outbound_url is not None:
        publish = outbound_publisher(outbound_url, producer)
        with ThreadingHTTPServer((host, port), handler_for(producer, require_client_identity=False, health_only=True)) as server:
            Thread(target=publish, daemon=True).start()
            server.serve_forever()
        return

    tls = TlsConfig.from_environment()
    with ReloadingTlsServer(
        (host, port), handler_for(producer, expected_client_identity=tls.expected_client_identity), tls,
    ) as server:
        stop = Event()
        watcher = Thread(target=server.watch_tls, args=(stop,), name="producer-tls-reload", daemon=True)
        watcher.start()
        try:
            print(f"OpenKubes observed-state producer listening with authenticated TLS on {host}:{port}{QUERY_PATH}", flush=True)
            server.serve_forever()
        finally:
            stop.set()
            watcher.join()


if __name__ == "__main__":
    main()
