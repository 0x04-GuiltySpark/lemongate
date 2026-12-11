"""Exercise explicit DNS/IP aliases against the reviewed AuthCrunch runtime."""

import contextlib
import http.cookiejar
import http.server
import json
import re
import secrets
import socket
import ssl
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path


def free_port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def check_aliases(binaries):
    """Keep aliases independently usable without weakening the origin boundary."""
    with (
        tempfile.TemporaryDirectory(prefix="lemongate-aliases-") as directory,
        contextlib.ExitStack() as cleanup,
    ):
        root = Path(directory)
        admin, regular, password = [secrets.token_hex(24) for _ in range(3)]
        seen = []

        class Upstream(http.server.BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_GET(self):
                self.respond()

            def do_POST(self):
                self.rfile.read(int(self.headers.get("Content-Length", "0")))
                self.respond()

            def respond(self):
                auth = self.headers.get("Authorization")
                seen.append(
                    (
                        self.path,
                        auth,
                        self.headers.get("Cookie"),
                        self.headers.get("Host"),
                        self.headers.get("Origin"),
                    )
                )
                self.send_response(
                    200 if auth in ("Bearer " + admin, "Bearer " + regular) else 401
                )
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(b'{"data":[]}')

        backend = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Upstream)
        backend_thread = threading.Thread(target=backend.serve_forever, daemon=True)
        backend_thread.start()
        cleanup.callback(backend_thread.join, timeout=5)
        cleanup.callback(backend.server_close)
        cleanup.callback(backend.shutdown)
        port, other_port = free_port(), free_port()
        while other_port == port:
            other_port = free_port()
        origins = [
            f"https://localhost:{port}",
            f"https://127.0.0.1:{port}",
            f"https://127.0.0.1:{other_port}",
        ]
        for name, value in [("admin", admin), ("password", password)]:
            path = root / name
            path.write_text(value)
            path.chmod(0o600)
        state = root / "state"
        subprocess.run(
            [
                binaries[0],
                "init",
                "--state",
                str(state),
                "--origin",
                origins[0],
                "--alias",
                origins[1],
                "--alias",
                origins[2],
                "--upstream",
                f"http://127.0.0.1:{backend.server_port}",
                "--admin-key-file",
                str(root / "admin"),
                "--password-file",
                str(root / "password"),
            ],
            check=True,
            stdout=subprocess.DEVNULL,
            timeout=15,
        )
        ca = state / "data/caddy/pki/authorities/local/root.crt"
        process = None
        with tempfile.TemporaryFile() as log:
            try:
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
                    stdout=log,
                    stderr=log,
                )
                deadline = time.monotonic() + 20
                while not ca.exists():
                    assert process.poll() is None, (
                        "alias runtime exited before CA creation"
                    )
                    assert time.monotonic() < deadline, "alias CA creation timed out"
                    time.sleep(0.05)
                ctx = ssl.create_default_context(cafile=str(ca))
                jars = [http.cookiejar.CookieJar() for _ in origins]
                openers = [
                    urllib.request.build_opener(
                        urllib.request.ProxyHandler({}),
                        urllib.request.HTTPCookieProcessor(jar),
                        urllib.request.HTTPSHandler(context=ctx),
                    )
                    for jar in jars
                ]

                def request(index, path, form=None, headers=None, method=None):
                    origin = origins[index]
                    h = {"Origin": origin, "Referer": origin + "/auth/"}
                    h.update(headers or {})
                    data = (
                        None if form is None else urllib.parse.urlencode(form).encode()
                    )
                    try:
                        response = openers[index].open(
                            urllib.request.Request(
                                origin + path, data=data, headers=h, method=method
                            ),
                            timeout=5,
                        )
                    except urllib.error.HTTPError as error:
                        response = error
                    with response:
                        return (
                            response.status,
                            response.read(),
                            response.headers,
                            response.url,
                        )

                for index, origin in enumerate(origins):
                    while True:
                        try:
                            status, _, _, final_url = request(index, "/auth/")
                            if status == 200:
                                break
                        except (OSError, urllib.error.URLError):
                            pass
                        assert process.poll() is None, "alias runtime exited"
                        assert time.monotonic() < deadline, (
                            "alias portal startup timed out"
                        )
                        time.sleep(0.05)
                    assert final_url.startswith(origin + "/"), (
                        "portal redirected an alias to the primary origin"
                    )
                    before_ping = len(seen)
                    for ping_path in ("/ping", "/ping/"):
                        status, body, headers, final_url = request(index, ping_path)
                        assert status == 200 and json.loads(body) == {"status": "ok"}
                        assert final_url == origin + ping_path, (
                            "ping redirected to login"
                        )
                        assert headers.get("Cache-Control") == "no-store"
                        assert headers.get_content_type() == "application/json"
                        assert "Set-Cookie" not in headers
                        head_status, head_body, _, _ = request(
                            index, ping_path, method="HEAD"
                        )
                        assert head_status == 200 and head_body == b""
                        status, _, headers, _ = request(index, ping_path, form={})
                        assert status == 405 and headers.get("Allow") == "GET, HEAD"
                    assert len(seen) == before_ping, "ping contacted native Lemonade"
                    assert (
                        request(
                            index,
                            "/ping/extra",
                            method="POST",
                            headers={"Authorization": "Bearer wrong"},
                        )[0]
                        == 403
                    )
                    hostile_forwarding = {
                        "Forwarded": 'for=192.0.2.1;host="unconfigured.invalid";proto=http',
                        "X-Forwarded-Host": "unconfigured.invalid",
                        "X-Forwarded-Proto": "http",
                        "X-Forwarded-Port": "80",
                        "X-Forwarded-For": "192.0.2.1",
                    }
                    status, _, _, final_url = request(
                        index, "/_lemongate/connect", headers=hostile_forwarding
                    )
                    assert status == 200 and final_url.startswith(origin + "/auth/"), (
                        "anonymous alias browser did not reach its own login page"
                    )
                    wrong_port_host = urllib.parse.urlsplit(origin).hostname + ":1"
                    for path in ("/auth/", "/_lemongate/connect", "/ping/"):
                        status, _, _, _ = request(
                            index, path, headers={"Host": wrong_port_host}
                        )
                        assert status == 421, (
                            "unconfigured Host port reached a portal/adapter route",
                            path,
                            status,
                        )
                    other = origins[(index + 1) % len(origins)]
                    assert (
                        request(
                            index,
                            "/auth/login",
                            {"username": "admin", "realm": "local"},
                            {"Origin": other},
                        )[0]
                        == 403
                    ), "cross-alias login request was accepted"
                    assert request(index, "/v1/models")[0] == 401
                    assert (
                        request(
                            index,
                            "/v1/models",
                            headers={"Authorization": "Bearer wrong"},
                        )[0]
                        == 401
                    )
                    status, body, _, final_url = request(
                        index,
                        "/auth/login",
                        {"username": "admin", "realm": "local"},
                        hostile_forwarding,
                    )
                    assert status == 200 and final_url.startswith(origin + "/"), (
                        "forwarding headers changed the username login origin"
                    )
                    sandbox = (
                        re.search(rb'name="sandbox_id"[^>]*value="([^"]+)"', body)
                        .group(1)
                        .decode()
                    )
                    action = (
                        re.search(rb'action="([^"]+/password-auth)"', body)
                        .group(1)
                        .decode()
                    )
                    status, _, _, final_url = request(
                        index,
                        action,
                        {"secret": password, "sandbox_id": sandbox},
                        hostile_forwarding,
                    )
                    assert status == 200 and final_url.startswith(origin + "/")
                    token = next(
                        cookie
                        for cookie in jars[index]
                        if cookie.name == "AUTHP_ACCESS_TOKEN"
                    )
                    assert (
                        token.secure
                        and token.has_nonstandard_attr("HttpOnly")
                        and not token.domain_specified
                    ), "alias access cookie is not host-scoped and secure"
                    status, body, _, _ = request(index, "/_lemongate/connect")
                    assert status == 200 and origin.encode() in body
                    assert admin.encode() not in body
                    assert request(index, "/_lemongate/ca.crt")[1] == ca.read_bytes()
                    status, _, _, _ = request(
                        index,
                        "/v1/models",
                        headers={"Authorization": "Bearer " + regular},
                    )
                    assert status == 200
                    assert seen[-1][1:4] == (
                        "Bearer " + regular,
                        None,
                        urllib.parse.urlsplit(origin).netloc,
                    ), "alias forwarding changed the native key, cookies or Host"
                    status, _, _, _ = request(index, "/internal/set", {"value": "test"})
                    assert status == 200 and seen[-1][1] == "Bearer " + admin
                    assert seen[-1][4] == origin, (
                        "upstream Origin lost the selected alias"
                    )
                    count = len(seen)
                    assert (
                        request(
                            index,
                            "/internal/set",
                            {"value": "test"},
                            {"Origin": other},
                        )[0]
                        == 403
                    ), "cross-alias browser mutation was accepted"
                    assert len(seen) == count, "cross-alias mutation reached upstream"
                    assert (
                        request(
                            index,
                            "/v1/models",
                            headers={
                                "Authorization": "Bearer " + regular,
                                "Origin": other,
                            },
                        )[0]
                        == 403
                    ), "cross-alias machine Origin was accepted"
                    status, body, _, _ = request(
                        index,
                        "/_lemongate/connect",
                        headers={
                            "X-Lemongate-Origin": "https://unconfigured.invalid",
                            "X-Forwarded-Host": "unconfigured.invalid",
                            "X-Forwarded-Proto": "http",
                        },
                    )
                    assert status == 200 and origin.encode() in body, (
                        "caller-supplied trusted origin was not overwritten"
                    )
                    count = len(seen)
                    status, _, _, _ = request(
                        index,
                        "/v1/models",
                        headers={
                            "Authorization": "Bearer " + regular,
                            "Host": "unconfigured.invalid",
                        },
                    )
                    assert status >= 400, "unconfigured HTTP Host reached a valid route"
                    assert len(seen) == count, "unknown Host reached upstream"
                # Host-only cookies must not be sent between the DNS and IP hosts.
                dns_cookie = next(
                    cookie for cookie in jars[0] if cookie.name == "AUTHP_ACCESS_TOKEN"
                )
                probe = urllib.request.Request(origins[1] + "/_lemongate/connect")
                jars[0].add_cookie_header(probe)
                assert dns_cookie.value not in probe.get_header("Cookie", ""), (
                    "DNS browser login cookie leaked to IP alias"
                )
                print(
                    "PASS: DNS/IP aliases, configured ports, trusted certificates, per-origin login/URLs, native keys and cross-origin guards"
                )
            finally:
                if process is not None:
                    process.terminate()
                    try:
                        process.wait(timeout=15)
                    except subprocess.TimeoutExpired:
                        process.kill()
                        process.wait()
            log.seek(0)
            contents = log.read()
            assert all(
                secret.encode() not in contents for secret in (admin, regular, password)
            ), "secret appeared in alias runtime logs"
