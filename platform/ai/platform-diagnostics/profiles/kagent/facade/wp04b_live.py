"""One default-off OK Shared Dev synthetic workload composition."""
from __future__ import annotations

import hashlib
import ipaddress
import json
import os
import secrets
import ssl
from datetime import datetime, timedelta, timezone
from pathlib import Path
import re
from urllib.parse import quote

import httpx

from app import app
from holmes_trial import (
    Capture, HolmesChat, HolmesWorkloadTrial, LIVE_REF_SOURCE, Observation, TimeWindow,
    diagnostic_error, install_workload_trial, verifier,
)

CLUSTER = "ok-shared"
NAMESPACE = "okai-diagnostics-synthetic"
CALLER = "console-wp04b"
AUDIENCE = "okai-wp04b"
MODEL = "anthropic/claude-sonnet-5-5"
ENDPOINT = "https://api.anthropic.com:443"
SCENARIOS = {
    "wp01-healthy": ("Deployment", "PT1H"),
    "wp01-crash": ("Deployment", "PT1H"),
    "wp01-image": ("Deployment", "PT1H"),
    "wp01-no-endpoints": ("Service", "PT1H"),
}
GRANTS = frozenset(
    (CALLER, (CLUSTER, NAMESPACE, name), duration) for name, (_, duration) in SCENARIOS.items()
) | {(CALLER, (CLUSTER, NAMESPACE, "wp01-healthy"), "P730D")}
NAME = re.compile(r"[a-z0-9](?:[-.a-z0-9]{0,251}[a-z0-9])?")
UID = re.compile(r"[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}")
ROOT = Path("/run/okai-wp04b")
IDENTITY = Path("/run/okai-collector")
CORE = Path("/run/okai-reasoning-core/verify.mjs")
RELEASE = Path("/run/okai-model-release/release.json")
EPOCH_FILE = Path("/tmp/okai-wp04b-epoch")
HOLMES_CA = Path("/run/holmes-public-ca/ca.crt")
HOLMES_BEARER = Path("/run/holmes-private-auth/api-key")


def read_json(path: Path, limit: int = 32768):
    with path.open("rb") as source:
        raw = source.read(limit + 1)
    if len(raw) > limit:
        raise ValueError("pilot configuration exceeds its size limit")
    return json.loads(raw)


class ModelRelease:
    """A founder grant is separate from target access and bound to one facade process."""

    def __init__(self, path: Path, epoch: str, now=None, *, target_grants=GRANTS):
        self.path = path
        self.epoch = epoch
        self.now = now or (lambda: datetime.now(timezone.utc))
        self.target_grants = frozenset(target_grants)
        # One grant per process keeps the fixed call budget intact if the file is replaced.
        self.bound = None
        self.admitted = set()

    def check(self, grant, invocation, *, spend=False):
        try:
            now = self.now()
            release = read_json(self.path)
            begin = datetime.fromisoformat(release["not_before"])
            end = datetime.fromisoformat(release["expires_at"])
            cap = release["max_admissions"]
            cases = release["targets"]
            if not isinstance(cases, list) or not cases or len(cases) > len(self.target_grants) or any(
                not isinstance(case, dict) for case in cases
            ):
                raise ValueError("invalid pilot grant targets")
            allowed = frozenset(
                (case.get("caller", CALLER), (case.get("cluster", CLUSTER),
                 case.get("namespace", NAMESPACE), case["workload"]), case["time_range"])
                for case in cases
            )
            if (
                release["approved"] is not True or release["epoch"] != self.epoch
                or release["model"] != MODEL or release["endpoint"] != ENDPOINT
                or not isinstance(release["approval_reference"], str) or not release["approval_reference"]
                or not begin <= now < end or end - begin > timedelta(hours=1)
                or type(cap) is not int or not 1 <= cap <= 10
                or not 1 <= len(allowed) <= len(self.target_grants) or not allowed <= self.target_grants or grant not in allowed
            ):
                raise ValueError("invalid pilot grant")
            if self.bound is not None and release != self.bound:
                raise ValueError("pilot grant was changed after admission")
            if spend:
                if invocation in self.admitted or len(self.admitted) >= cap:
                    raise ValueError("pilot call budget exhausted")
                self.admitted.add(invocation)
            self.bound = release
        except (OSError, KeyError, TypeError, ValueError):
            raise diagnostic_error(403, "model_release_closed", "model data release is closed for this workload") from None


def facts_digest(facts):
    raw = json.dumps(facts, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()
    return "sha256:" + hashlib.sha256(raw).hexdigest()


def controller(obj, kind, owner):
    references = obj["metadata"].get("ownerReferences", [])
    matches = [
        ref for ref in references
        if ref.get("controller") is True and ref.get("kind") == kind
        and ref.get("uid") == owner["uid"] and ref.get("name") == owner["name"]
    ]
    if len(matches) != 1:
        raise ValueError("observation is outside the registered ownership chain")


def count(value):
    if type(value) is not int or not 0 <= value <= 10000:
        raise ValueError("unapproved observation value")
    return value


class Collector:
    """GET only the accepted fixtures and validate UID and controller binding before projection."""

    def __init__(self, registry, *, identity=IDENTITY, origin=None, cluster=CLUSTER,
                 kube_system_uid=None, scenarios=None):
        self.registry = registry
        self.cluster = cluster
        self.scenarios = SCENARIOS if scenarios is None else scenarios
        self.kube_system_uid = kube_system_uid
        if scenarios is not None and not (kube_system_uid and UID.fullmatch(kube_system_uid)):
            raise ValueError("custom collection scope requires a pinned cluster UID")
        self.identity = identity
        if origin is None:
            ip = ipaddress.ip_address(os.environ["KUBERNETES_SERVICE_HOST"])
            origin = f"https://[{ip}]:443" if ip.version == 6 else f"https://{ip}:443"
        self.origin = origin
        self.tls = ssl.create_default_context(cafile=str(identity / "ca.crt"))
        if set(registry) != self.scenarios.keys():
            raise ValueError("the collector requires the five accepted requests")
        for workload, (kind, _) in self.scenarios.items():
            entry = registry[workload]
            keys = {"service", "slice"} if kind == "Service" else {"deployment", "replicaset", "pod"}
            if workload == "wp01-image":
                keys.add("event")
            if set(entry) != keys:
                raise ValueError("unexpected workload resource registry")
            if entry["service" if kind == "Service" else "deployment"]["name"] != workload:
                raise ValueError("fixture name must match the target grant")
            if any(set(record) != {"name", "uid"} or not NAME.fullmatch(record["name"])
                   or not UID.fullmatch(record["uid"]) for record in entry.values()):
                raise ValueError("invalid resource name or UID")

    async def read(self, session, group, resource, exact, kind, *, namespace=NAMESPACE):
        name = quote(exact["name"], safe="")
        prefix = f"/namespaces/{namespace}" if namespace is not None else ""
        url = f"{self.origin}{group}{prefix}/{resource}/{name}"
        async with session.stream("GET", url) as response:
            if response.status_code != 200:
                raise ValueError("registered observation unavailable")
            raw = bytearray()
            async for data in response.aiter_bytes():
                raw.extend(data)
                if len(raw) > 262144:
                    raise ValueError("observation exceeds the size limit")
        obj = json.loads(raw)
        meta = obj["metadata"]
        if obj["kind"] != kind or meta.get("namespace") != namespace or any(meta[k] != exact[k] for k in exact):
            raise ValueError("resource differs from the accepted binding")
        return obj

    async def __call__(self, target, time_range, duration):
        cluster, namespace, workload = target
        scenario = self.scenarios.get(workload)
        historical = time_range == "P730D" and workload == "wp01-healthy"
        if (cluster, namespace) != (self.cluster, NAMESPACE) or not scenario or (time_range != scenario[1] and not historical):
            raise ValueError("target lacks a trusted registration")
        if time_range == "P730D":
            # This pilot has no historical collector. Avoid current-resource reads and model release.
            return self.capture(target, duration, [("coverage", {"window_covered": False})])

        entry = self.registry[workload]
        token = (self.identity / "token").read_text().strip()
        headers = {"Authorization": f"Bearer {token}", "Accept": "application/json"}
        async with httpx.AsyncClient(verify=self.tls, headers=headers, trust_env=False,
                                     follow_redirects=False, timeout=3.0) as session:
            if self.kube_system_uid is not None:
                await self.read(session, "/api/v1", "namespaces",
                                {"name": "kube-system", "uid": self.kube_system_uid},
                                "Namespace", namespace=None)
            if "service" in entry:
                service = await self.read(session, "/api/v1", "services", entry["service"], "Service")
                if service.get("spec", {}).get("selector") != {"app": "wp01-healthy-typo"}:
                    raise ValueError("the approved synthetic Service selector changed")
                part = await self.read(session, "/apis/discovery.k8s.io/v1", "endpointslices", entry["slice"], "EndpointSlice")
                controller(part, "Service", entry["service"])
                if part["metadata"]["labels"]["kubernetes.io/service-name"] != workload:
                    raise ValueError("EndpointSlice belongs to another Service")
                endpoints = part["endpoints"]
                if endpoints is None:
                    endpoints = []
                if not isinstance(endpoints, list):
                    raise ValueError("invalid endpoint observation")
                values = [("service-endpoints", {"endpoints": count(sum(
                    ep.get("conditions", {}).get("ready") is not False for ep in endpoints
                ))})]
            else:
                values = await self.deployment(session, entry, workload)
        return self.capture(target, duration, [("coverage", {"window_covered": True}), *values])

    async def deployment(self, session, entry, workload):
        app_path = "/apis/apps/v1"
        deploy = await self.read(session, app_path, "deployments", entry["deployment"], "Deployment")
        if deploy["spec"]["selector"] != {"matchLabels": {"app": workload, "openkubes.io/evaluation": "wp04b"}}:
            raise ValueError("the approved synthetic Deployment selector changed")
        replica = await self.read(session, app_path, "replicasets", entry["replicaset"], "ReplicaSet")
        controller(replica, "Deployment", entry["deployment"])
        pod = await self.read(session, "/api/v1", "pods", entry["pod"], "Pod")
        controller(pod, "ReplicaSet", entry["replicaset"])
        if pod["metadata"]["labels"].get("openkubes.io/evaluation") != "wp04b":
            raise ValueError("Pod is outside the pilot fixture profile")
        state, = pod["status"]["containerStatuses"]
        if state["name"] != workload:
            raise ValueError("container is outside the pilot fixture profile")
        waiting = state["state"].get("waiting", {}).get("reason")
        reason = "Running" if "running" in state["state"] else waiting
        reason = reason if reason in {"Running", "CrashLoopBackOff", "ImagePullBackOff"} else "Unknown"
        counts = {"desired_replicas": count(deploy["spec"]["replicas"]),
                  "ready_replicas": count(deploy.get("status", {}).get("readyReplicas", 0))}
        container = {"waiting_reason": reason, "restart_count": count(state["restartCount"])}
        last = state.get("lastState", {}).get("terminated", {})
        if "exitCode" in last:
            container["exit_code"] = count(last["exitCode"])
        values = [("deployment-status", counts), ("pod-status", container)]
        if "event" in entry:
            event = await self.read(session, "/api/v1", "events", entry["event"], "Event")
            item = event["involvedObject"]
            if item.get("kind") != "Pod" or item.get("namespace") != NAMESPACE or any(
                item.get(k) != entry["pod"][k] for k in ("name", "uid")
            ):
                raise ValueError("Event refers to an unregistered Pod")
            message = event.get("message", "")
            refused = (event.get("type") == "Warning" and event.get("reason") in {"Failed", "ErrImagePull"}
                       and "127.0.0.1:1/" in message and "connect: connection refused" in message)
            values.append(("event-observation", {"registry_connection_refused": refused}))
        return values

    @staticmethod
    def capture(target, duration, values):
        observed = datetime.now(timezone.utc)
        return Capture(TimeWindow(start=observed - duration, end=observed), tuple(
            Observation("wp04b-" + kind, kind, target, observed, facts_digest(facts), facts, LIVE_REF_SOURCE)
            for kind, facts in values
        ))


async def stop_unconfirmed():
    # HTTP cancellation closes the exchange. This process has no provider-write permissions.
    # Require the owner to terminate the provider and start a fresh, separately approved window.
    return False


def create_app():
    if os.environ.get("OKAI_WP04B_MODE") != "shared-dev-synthetic":
        raise RuntimeError("the WP04b composition requires explicit Dev evaluation opt-in")
    auth = app.state.consumer_auth
    if (auth is None or auth.issuer != os.environ.get("OKAI_WP04B_CONSOLE_ISSUER") or auth.audience != AUDIENCE or auth.cluster != CLUSTER
            or auth.max_token_lifetime > 60 or auth.investigation_targets
            or auth.grants != {CALLER: frozenset({("investigate_workload", NAMESPACE)})}):
        raise RuntimeError("invalid dedicated Console technical caller profile")
    epoch = secrets.token_hex(24)
    tls = ssl.create_default_context(cafile=str(HOLMES_CA))
    bearer = HOLMES_BEARER.read_text().strip()
    if not bearer or any(x.isspace() for x in bearer):
        raise RuntimeError("invalid private provider credential")
    chat = HolmesChat(origin="https://okai-holmes.okai-diagnostics-eval.svc.cluster.local:80",
                      model="okai-sonnet55", bearer=bearer, tls_context=tls, stop_runtime=stop_unconfirmed)
    collector = Collector(read_json(ROOT / "collector-registry.json"), identity=IDENTITY)
    trial = HolmesWorkloadTrial(
        target_grants=GRANTS, release_grants=GRANTS, collect=collector, propose=chat,
        verify=verifier("/usr/local/bin/node", str(CORE), source=LIVE_REF_SOURCE),
        timeout=30, live_release=ModelRelease(RELEASE, epoch),
    )
    install_workload_trial(app, trial, evaluation_only=True)
    EPOCH_FILE.write_text(epoch + "\n")
    return app
