"""Start the candidate image's Uvicorn on isolated loopback with ephemeral inputs."""

import json
import os
from pathlib import Path
import signal
import ssl
import subprocess
import sys
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.request import ProxyHandler, Request, build_opener

from jwt.algorithms import RSAAlgorithm

from consumer_fixture import ISSUER, fixture_token, signing_key
from test_wp04b_live import registry


def smoke():
    if os.getuid() != 1000:
        raise RuntimeError("The diagnostics image must run as UID 1000.")
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        key = RSAAlgorithm.to_jwk(signing_key().public_key(), as_dict=True)
        key.update(kid="offline", alg="RS256", use="sig")
        (root / "auth.json").write_text(json.dumps({
            "issuer": ISSUER, "audience": "okai-wp04b", "cluster": "ok-shared",
            "max_token_lifetime_seconds": 60, "jwks": {"keys": [key]},
            "grants": {"console-wp04b": [{"operation": "investigate_workload",
                                          "namespace": "okai-diagnostics-synthetic"}]},
        }))
        (root / "collector-registry.json").write_text(json.dumps(registry()))
        (root / "ca.crt").write_bytes(Path(ssl.get_default_verify_paths().cafile).read_bytes())
        (root / "api-key").write_text("ephemeral-offline-bearer")
        env = {**os.environ, "OKAI_WP04B_MODE": "shared-dev-synthetic", "OKAI_WP04B_CONSOLE_ISSUER": ISSUER,
               "KUBERNETES_SERVICE_HOST": "192.0.2.1", "DIAGNOSTICS_AUTH_PROFILE": str(root / "auth.json")}
        child = subprocess.Popen([sys.executable, __file__, str(root)], env=env, start_new_session=True)
        try:
            opener = build_opener(ProxyHandler({}))
            base = "http://127.0.0.1:18080"
            deadline = time.monotonic() + 8
            while time.monotonic() < deadline:
                if child.poll() is not None:
                    raise RuntimeError("The facade exited during startup.")
                try:
                    with opener.open(base + "/healthz", timeout=1) as response:
                        if response.status == 200:
                            break
                except URLError:
                    time.sleep(0.1)
            else:
                raise RuntimeError("The facade failed to become live within the startup deadline.")
            if not (root / "epoch").is_file():
                raise RuntimeError("The facade did not start its pilot epoch.")
            now = int(time.time())
            token = fixture_token(subject="console-wp04b", aud="okai-wp04b", iat=now, exp=now + 45)
            request = Request(base + "/v1/investigate_workload", method="POST",
                              headers={"Content-Type": "application/json", "Authorization": "Bearer " + token},
                              data=json.dumps({"cluster": "ok-shared", "namespace": "okai-diagnostics-synthetic",
                                               "workload": "wp01-healthy", "time_range": "PT1H"}).encode())
            try:
                with opener.open(request, timeout=2):
                    raise RuntimeError("The offline pilot unexpectedly admitted model data release.")
            except HTTPError as error:
                with error:
                    if error.code != 403 or json.load(error).get("code") != "model_release_closed":
                        raise RuntimeError("The startup check did not reach the closed model release gate.") from None
        finally:
            if child.poll() is None:
                os.killpg(child.pid, signal.SIGTERM)
                try:
                    child.wait(timeout=4)
                except subprocess.TimeoutExpired:
                    os.killpg(child.pid, signal.SIGKILL)
                    child.wait()
    print("Non-root Uvicorn factory started and rejected model release on isolated loopback.")


if __name__ == "__main__":
    if len(sys.argv) == 1:
        smoke()
    else:
        import uvicorn
        import wp04b_live as live

        root = Path(sys.argv[1])
        live.ROOT = live.IDENTITY = root
        live.EPOCH_FILE = root / "epoch"
        live.HOLMES_CA = root / "ca.crt"
        live.HOLMES_BEARER = root / "api-key"
        uvicorn.run("wp04b_live:create_app", factory=True, host="127.0.0.1", port=18080, access_log=False)
