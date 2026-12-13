#!/usr/bin/env python3
"""Exercise generated collector settings with real vmagent and native HTTP and remote-write TLS peers."""

import base64
import http.server
import json
import os
import pathlib
import ssl
import subprocess
import tempfile
import threading
import uuid

ROOT = pathlib.Path(__file__).resolve().parents[1]
IMAGE = os.environ.get("VMAGENT_TEST_IMAGE", "docker.io/victoriametrics/vmagent:latest")


def main():
    received = threading.Event()
    scraped = threading.Event()
    requests = []
    scrape_requests = []
    host = os.environ.get("VMAGENT_TEST_HOST", "127.0.0.1")
    api_key = "synthetic-regular-key-12345"
    username = 'metrics user:"quoted"'
    password = "synthetic p'ass$word"
    expected_auth = (
        "Basic " + base64.b64encode((username + ":" + password).encode()).decode()
    )

    class Peer(http.server.BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_GET(self):
            scrape_requests.append((self.path, self.headers.get("Authorization")))
            if (
                self.path != "/metrics"
                or self.headers.get("Authorization") != "Bearer " + api_key
            ):
                self.send_error(401)
                return
            self.send_response(200)
            self.send_header("Content-Type", "text/plain; version=0.0.4")
            self.end_headers()
            self.wfile.write(b"# TYPE lemonade_server_up gauge\nlemonade_server_up 1\n")
            scraped.set()

        def do_POST(self):
            body = self.rfile.read(int(self.headers["Content-Length"]))
            requests.append((self.path, self.headers, body))
            if self.headers.get("Authorization") != expected_auth:
                self.send_error(401)
                return
            self.send_response(204)
            self.end_headers()
            if body:
                received.set()

    with tempfile.TemporaryDirectory(prefix=".monitoring-test-", dir=ROOT) as folder:
        config = pathlib.Path(folder)
        subprocess.run(
            [
                "openssl",
                "req",
                "-x509",
                "-newkey",
                "rsa:2048",
                "-nodes",
                "-days",
                "1",
                "-keyout",
                str(config / "key.pem"),
                "-out",
                str(config / "root.crt"),
                "-subj",
                f"/CN={host}",
                "-addext",
                f"subjectAltName=IP:{host}",
            ],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        peer = http.server.ThreadingHTTPServer((host, 0), Peer)
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        context.load_cert_chain(config / "root.crt", config / "key.pem")
        peer.socket = context.wrap_socket(peer.socket, server_side=True)
        threading.Thread(target=peer.serve_forever, daemon=True).start()
        native = http.server.ThreadingHTTPServer((host, 0), Peer)
        threading.Thread(target=native.serve_forever, daemon=True).start()
        origin = f"https://{host}:{peer.server_port}"
        env = dict(
            os.environ,
            origins=origin,
            metrics_upstream=f"http://127.0.0.1:{native.server_port}",
            metrics_url=origin + "/write",
            metrics_user=username,
            metrics_password=password,
            metrics_cluster="test cluster",
            metrics_key=api_key,
        )
        subprocess.run(
            [
                "bash",
                "-c",
                'source ./install.sh; write_monitoring_config "$1"',
                "bash",
                folder,
            ],
            cwd=ROOT,
            env=env,
            check=True,
        )
        with (config / "args").open("a") as output:
            output.write("-remoteWrite.tlsCAFile=/config/root.crt\n")
        settings = json.loads((config / "prometheus.yml").read_text())
        assert settings["global"]["scrape_interval"] == "10s"
        assert settings["global"]["external_labels"]["node_cluster"] == "test cluster"
        job = settings["scrape_configs"][0]
        assert job["scheme"] == "http" and "tls_config" not in job
        assert job["static_configs"][0]["targets"] == [
            f"127.0.0.1:{native.server_port}"
        ]
        assert job["relabel_configs"] == [
            {"target_label": "instance", "replacement": origin.removeprefix("https://")}
        ]
        # Johnson's inner Docker host has a separate loopback namespace. Only the
        # fixture destination is remapped; production output was checked above.
        if host != "127.0.0.1":
            job["static_configs"][0]["targets"] = [f"{host}:{native.server_port}"]
            (config / "prometheus.yml").write_text(json.dumps(settings))
        assert password not in (config / "args").read_text()
        container = "lemongate-metrics-test-" + uuid.uuid4().hex[:10]
        queue = config / "queue"
        queue.mkdir()
        user = f"{os.getuid()}:{os.getgid()}"
        try:
            subprocess.run(
                [
                    "docker",
                    "run",
                    "--rm",
                    "--network",
                    "none",
                    "--user",
                    user,
                    "-v",
                    folder + ":/config:ro",
                    IMAGE,
                    "-promscrape.config=/config/prometheus.yml",
                    "-promscrape.config.dryRun",
                ],
                check=True,
                stdout=subprocess.DEVNULL,
            )
            subprocess.run(
                [
                    "docker",
                    "run",
                    "--detach",
                    "--name",
                    container,
                    "--network",
                    "host",
                    "--user",
                    user,
                    "--read-only",
                    "--cap-drop",
                    "ALL",
                    "--security-opt",
                    "no-new-privileges",
                    "--tmpfs",
                    "/tmp:rw,noexec,nosuid,size=16m",
                    "-v",
                    folder + ":/config:ro",
                    "-v",
                    str(queue) + ":/queue",
                    "--entrypoint",
                    "/bin/sh",
                    IMAGE,
                    "/config/start.sh",
                ],
                check=True,
                stdout=subprocess.DEVNULL,
            )
            assert scraped.wait(25), "Native HTTP/Bearer scrape did not arrive"
            assert received.wait(25), "Authenticated remote write did not arrive"
            path, headers, body = next(
                r for r in requests if r[1].get("Authorization") == expected_auth
            )
            assert path == "/write" and body
            assert scrape_requests and all(
                r == ("/metrics", "Bearer " + api_key) for r in scrape_requests
            ), "Unexpected unauthenticated probe or discovery request"
            assert headers["Content-Encoding"] == "snappy"
            assert headers["Content-Type"] == "application/x-protobuf"
            assert headers["X-Prometheus-Remote-Write-Version"] == "0.1.0"
            inspect = json.loads(
                subprocess.check_output(["docker", "inspect", container])
            )[0]
            assert password not in json.dumps(inspect["Config"])
            print(
                "PASS real vmagent: generated loopback config, HTTP/Bearer scrape without probes, quoted basic auth, Prometheus remote write and private password file"
            )
        except Exception:
            subprocess.run(["docker", "logs", "--tail", "35", container], check=False)
            raise
        finally:
            subprocess.run(
                ["docker", "rm", "--force", container],
                check=False,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
            native.shutdown()
            native.server_close()
            peer.shutdown()
            peer.server_close()


if __name__ == "__main__":
    main()
