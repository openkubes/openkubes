"""Read the checksummed WP01 synthetic collector captures. No Kubernetes client."""
from datetime import datetime
from hashlib import sha256
import json
from pathlib import Path

from app import TimeWindow
from holmes_trial import Capture, Observation

CLUSTER = "kind-okai-integration"
NAMESPACE = "okai-wp01-29bdf6a5"
CAPTURED = datetime.fromisoformat("2026-12-23T11:47:53+00:00")
SNAPSHOT_SHA = "c65fea5dd4a86be8003e539fac9fcdfe078f833a420181fdd217508d6173ba1b"
CASES = (
    ("wp01-healthy", "PT1H", "healthy"),
    ("wp01-crash", "PT1H", "crash_loop"),
    ("wp01-image", "PT1H", "image_pull"),
    ("wp01-no-endpoints", "PT1H", "selector_mismatch"),
    ("wp01-healthy", "P730D", "abstain"),
)


def facts_digest(facts):
    return "sha256:" + sha256(json.dumps(facts, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def observations(target, items):
    return Capture(TimeWindow(start=CAPTURED, end=CAPTURED), tuple(
        Observation("wp02-" + signal, signal, target, CAPTURED, facts_digest(facts), facts)
        for signal, facts in items
    ))


def recorded_collector(snapshot: Path):
    raw = snapshot.read_bytes()
    if sha256(raw).hexdigest() != SNAPSHOT_SHA:
        raise ValueError("capture differs from the verified WP01 collector output")
    captured = json.loads(raw)
    workloads = {(workload, window) for workload, window, _ in CASES}

    async def collect(target, window, _duration):
        cluster, ns, workload = target
        if (cluster, ns) != (CLUSTER, NAMESPACE) or (workload, window) not in workloads:
            raise ValueError("target is outside the recorded capture registry")
        covered = window == "PT1H"
        fields = [("coverage", {"window_covered": covered})]
        if not covered:
            # This capture has no historical data for the WP01 ticket. Current Pod
            # observations are deliberately not repurposed as historic evidence.
            return observations(target, fields)
        if workload == "wp01-no-endpoints":
            selector = captured["service"]["selector"]
            matched = sum(all(pod["labels"].get(k) == v for k, v in selector.items()) for pod in captured["pods"])
            fields += [("service-endpoints", {"endpoints": len(captured["endpoints"]), "matching_pods": matched})]
        else:
            deployment, = [item for item in captured["deployments"] if item["name"] == workload]
            selector = deployment["spec"]["selector"]["matchLabels"]
            pod, = [item for item in captured["pods"] if all(item["labels"].get(k) == v for k, v in selector.items())]
            status, = pod["status"]["containerStatuses"]
            pod_facts = {"restart_count": status["restartCount"],
                         "waiting_reason": status["state"].get("waiting", {}).get("reason", "Running")}
            if "terminated" in status["lastState"]:
                pod_facts["exit_code"] = status["lastState"]["terminated"]["exitCode"]
            fields += [("deployment-status", {"desired_replicas": deployment["spec"]["replicas"],
                                             "ready_replicas": deployment["status"].get("readyReplicas", 0)}),
                       ("pod-status", pod_facts)]
            events = [event for event in captured["events"] if event["object"] == pod["name"]]
            if any("connect: connection refused" in e["message"] and e["reason"] == "Failed" for e in events):
                fields.append(("event-observation", {"registry_connection_refused": True}))
        return observations(target, fields)

    return collect
