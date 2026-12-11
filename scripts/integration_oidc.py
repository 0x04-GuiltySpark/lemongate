#!/usr/bin/env python3
"""Qualify subject admission against a signed synthetic OIDC issuer on loopback.

Requires the three integration.py binary env vars plus LEMONGATE_OIDC_FIXTURE_TEST
(pointing to a build of ./scripts/oidc_fixture). Never contacts a real IdP.
"""

import base64
import http.cookiejar
import json
import os
import secrets
import socket
import ssl
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path


def main():
    names = [
        "LEMONGATE_BINARY_TEST",
        "LEMONGATE_ADAPTER_TEST",
        "LEMONGATE_AUTHCRUNCH_TEST",
        "LEMONGATE_OIDC_FIXTURE_TEST",
    ]
    binaries = [str(Path(os.environ[name]).resolve(strict=True)) for name in names]
    with tempfile.TemporaryDirectory(prefix="lemongate-oidc-") as directory:
        root = Path(directory)
        children = []
        with tempfile.TemporaryFile() as logs:
            try:
                fixture = subprocess.Popen(
                    [binaries[3], "--dir", str(root)], stdout=logs, stderr=logs
                )
                children.append(fixture)
                deadline = time.monotonic() + 20
                while not (root / "fixture.json").exists():
                    assert fixture.poll() is None, "OIDC fixture exited"
                    assert time.monotonic() < deadline, "OIDC fixture startup timed out"
                    time.sleep(0.05)
                issuer = json.loads((root / "fixture.json").read_text())["issuer"]
                with socket.socket() as sock:
                    sock.bind(("127.0.0.1", 0))
                    port = sock.getsockname()[1]
                origin = f"https://127.0.0.1:{port}"
                for name in ("password", "admin", "oauth-secret"):
                    path = root / name
                    path.write_text(secrets.token_hex(24))
                    path.chmod(0o600)
                state = root / "state"
                subprocess.run(
                    [
                        binaries[0],
                        "init",
                        "--state",
                        str(state),
                        "--origin",
                        origin,
                        "--admin-key-file",
                        str(root / "admin"),
                        "--password-file",
                        str(root / "password"),
                    ],
                    check=True,
                    stdout=subprocess.DEVNULL,
                )
                config = json.loads((state / "config.json").read_text())
                config["federation"] = {
                    "driver": "generic",
                    "issuer": issuer,
                    "client_id": "lemongate-fixture",
                    "client_secret_file": str(root / "oauth-secret"),
                    "allowed_subjects": ["immutable-owner-123"],
                }
                (state / "config.json").write_text(json.dumps(config))
                env = os.environ.copy()
                env["SSL_CERT_FILE"] = str(root / "issuer-ca.crt")
                process = subprocess.Popen(
                    [
                        binaries[0],
                        "run",
                        "--state",
                        str(state),
                        "--authcrunch",
                        binaries[2],
                        "--adapter",
                        binaries[1],
                    ],
                    env=env,
                    stdout=logs,
                    stderr=logs,
                )
                children.append(process)
                ca = state / "data/caddy/pki/authorities/local/root.crt"
                while not ca.exists():
                    assert process.poll() is None, "gateway exited during OIDC setup"
                    assert time.monotonic() < deadline, (
                        "gateway certificate creation timed out"
                    )
                    time.sleep(0.05)
                ctx = ssl.create_default_context(cafile=str(ca))
                ctx.load_verify_locations(cafile=str(root / "issuer-ca.crt"))
                for subject, allowed in [
                    ("attacker-subject", False),
                    ("immutable-owner-123", True),
                ]:
                    (root / "subject").write_text(subject)
                    jar = http.cookiejar.CookieJar()
                    opener = urllib.request.build_opener(
                        urllib.request.ProxyHandler({}),
                        urllib.request.HTTPCookieProcessor(jar),
                        urllib.request.HTTPSHandler(context=ctx),
                    )

                    def get(path, opener=opener):
                        try:
                            response = opener.open(origin + path, timeout=5)
                        except urllib.error.HTTPError as error:
                            response = error
                        with response:
                            return response.status, response.read()

                    while True:
                        try:
                            status, login_page = get("/auth/")
                            if status == 200:
                                break
                        except (OSError, urllib.error.URLError):
                            pass
                        assert process.poll() is None, "gateway exited"
                        assert time.monotonic() < deadline, "gateway startup timed out"
                        time.sleep(0.05)
                    assert b"data-local-auto" not in login_page, (
                        "local auto-selection hid the external provider"
                    )
                    assert b'href="oauth2/external?' in login_page
                    assert b"Use password" in login_page
                    status, _response_body = get("/auth/oauth2/external")
                    token = next(
                        cookie.value
                        for cookie in jar
                        if cookie.name == "AUTHP_ACCESS_TOKEN"
                    )
                    claims = json.loads(
                        base64.urlsafe_b64decode(token.split(".")[1] + "===")
                    )
                    assert claims["origin"] == "external", (
                        "unexpected identity origin normalization"
                    )
                    roles = claims.get("roles", [])
                    if allowed:
                        assert "lemongate/admin" in roles, (
                            "allowed subject lacks explicit admin grant"
                        )
                    else:
                        assert not {"authp/admin", "lemongate/admin"}.intersection(
                            roles
                        ), "upstream role bypassed subject admission"
                    status, body = get("/_lemongate/connect")
                    if allowed:
                        assert status == 200 and b"/_lemongate/ca.crt" in body, (
                            "allowed subject did not reach onboarding"
                        )
                    else:
                        assert status == 403, "disallowed subject gained administration"

                print(
                    "PASS: signed OIDC issuer; unverified spoofed email and upstream admin roles denied; immutable allowed subject admitted"
                )
            except Exception:
                logs.seek(0)
                for line in logs.read().decode(errors="replace").splitlines():
                    try:
                        entry = json.loads(line)
                        if entry.get("level") in ("warn", "error"):
                            print("fixture diagnostic:", entry.get("msg"), "")
                    except ValueError:
                        pass
                raise
            finally:
                for child in reversed(children):
                    child.terminate()
                    try:
                        child.wait(timeout=15)
                    except subprocess.TimeoutExpired:
                        child.kill()
                        child.wait()


if __name__ == "__main__":
    main()
