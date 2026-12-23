"""Local Console evaluation entry point using the qualified facade and recorded WP02 decisions."""

import asyncio
import json
import os
import socket
import sys
from pathlib import Path

import uvicorn

from app import app
from consumer_auth import AuthProfile, ConsumerAuth
from holmes_trial import ABSTENTION, FINDINGS, HolmesWorkloadTrial, install_workload_trial, release_packet, verifier
from wp02_fixture import CASES, CLUSTER, NAMESPACE, recorded_collector


async def run():
    config = json.loads(sys.stdin.readline())
    subject = config["subject"]
    app.state.consumer_auth = ConsumerAuth(AuthProfile(
        issuer=config["issuer"], audience=config["audience"], cluster=CLUSTER,
        jwks={"keys": [config["key"]]}, max_token_lifetime_seconds=60,
        grants={subject: [{"operation": "investigate_workload", "namespace": NAMESPACE}]},
    ))
    capture = recorded_collector(Path(os.environ["WP02_CAPTURE"]))
    verify = verifier(os.environ["WP02_NODE"], os.environ["WP02_CORE"])
    archived = Path(os.environ["WP03_RECORDED_REPORTS"])
    grants = []
    titles = (
        "Healthy Deployment", "CrashLoopBackOff", "ImagePullBackOff",
        "Service without endpoints", "Insufficient diagnostic evidence",
    )
    replay = {}
    scenarios = []
    for index, (workload, window, decision) in enumerate(CASES):
        target = (CLUSTER, NAMESPACE, workload)
        observation = await capture(target, window, None)
        recorded = json.loads((archived / f"case-{index + 1:02}.json").read_bytes())
        if (tuple(recorded[key] for key in ("cluster", "namespace", "workload")) != target
                or recorded["summary"] != FINDINGS.get(decision, ABSTENTION)
                or recorded["evidence"] != [item.ref().model_dump(mode="json", exclude_none=True) for item in observation.observations]):
            raise ValueError("the archived WP02 result differs from the pinned observation or disposition")
        key = json.dumps(release_packet(target, observation), sort_keys=True)
        if key in replay:
            raise ValueError("ambiguous recorded model packet")
        replay[key] = decision
        grants.append((subject, target, window))
        scenarios.append({
            "id": workload if index < 4 else "wp01-healthy-history",
            "title": titles[index],
            "target": {"cluster": CLUSTER, "namespace": NAMESPACE,
                       "workload": {"kind": "Service" if index == 3 else "Deployment", "name": workload}},
            "timeRange": window,
            "fixtureObservedAt": observation.window.end.isoformat(),
        })

    async def propose(packet):
        # Replay the captured model disposition while exercising disconnect on the real HTTP facade.
        await asyncio.sleep(.35)
        try:
            return replay[json.dumps(packet, sort_keys=True)]
        except KeyError:
            raise ValueError("no archived model result for this packet") from None

    install_workload_trial(app, HolmesWorkloadTrial(
        target_grants=grants, release_grants=grants, collect=capture, propose=propose, verify=verify,
    ), evaluation_only=True)
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        server = uvicorn.Server(uvicorn.Config(
            app, access_log=False, log_level="critical", lifespan="off", timeout_graceful_shutdown=1,
        ))
        serving = asyncio.create_task(server.serve(sockets=[sock]))
        for _ in range(100):
            if server.started:
                break
            if serving.done():
                await serving
                raise RuntimeError("evaluation facade did not start")
            await asyncio.sleep(.05)
        else:
            raise TimeoutError("evaluation facade did not start")
        print(json.dumps({"port": sock.getsockname()[1], "scenarios": scenarios}), flush=True)
        await serving


if __name__ == "__main__":
    asyncio.run(run())
