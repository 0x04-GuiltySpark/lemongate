# Monitor Lemonade with vmagent

LemonGate exposes native Prometheus metrics at **`/metrics`**, authenticated with the regular `LEMONADE_API_KEY`. The administrator key stays on the server.

## Guided setup

Run the [quick installer](../README.md#quick-start-or-upgrade) and answer **y** to metrics forwarding. Enter:

| Prompt | Value |
| --- | --- |
| `METRICS_REMOTE_WRITE_URL` | Your HTTPS Prometheus-compatible remote-write endpoint. |
| `METRICS_REMOTE_WRITE_BASIC_AUTH_USER` | Optional username; Enter skips basic auth. |
| `METRICS_REMOTE_WRITE_BASIC_AUTH_PASS` | Password, entered without echo. |
| `NODE_CLUSTER` | Optional cluster label, default `default`. |

The local collector scrapes Lemonade directly over authenticated HTTP loopback, using the gateway’s configured upstream. Metrics forwarding to the remote receiver uses HTTPS. This avoids a proxy authentication probe and its native 401 log every ten seconds. Remote API calls through LemonGate verify new or expired key fingerprints; see [authentication checks](troubleshooting.md#repeated-model-list-401s-in-lemonade-logs).

The installer reuses the native regular key, or prompts if it cannot read its literal configuration. vmagent runs as the same rootless `lemongate` account, with its own user service and persistent queue. Podman is required for the collector, including alongside a binary gateway.

Defaults are written to private files; no container environment variables are needed:

| Setting | Value |
| --- | --- |
| `node_id`, `node_name` | Server `hostname -s`. |
| `node_cluster` | Your chosen cluster. |
| Log timezone | Host timezone; UTC fallback. |
| Scrape interval | `10s`. |
| Remote-write protocol | Prometheus. |
| Maximum disk queue | `1GB` per remote-write URL; oldest samples drop when full. |
| Diagnostics | `127.0.0.1:18429`, accessible on the server. |

Files live in `/var/lib/lemongate/.local/share/lemongate/monitoring`: `prometheus.yml`, one runtime argument per line in `args`, `start.sh`, private `api-key` and `remote-password`, and forwarding `settings.json`. The shell wrapper reads argument lines literally, without evaluating shell code. The remote password is passed through a file, not a process argument. Backups include these private settings.

Rerun the installer to keep and restart forwarding, or answer **y** to change its settings. Gateway upgrades regenerate the local scrape target and preserve the queue and public `instance` label. After rotating the regular native key, reconfigure metrics too. Collector setup failure preserves the working gateway and attempts to restore an existing collector. Its health endpoint confirms local startup; check the remote backend for delivery.

## Compose alternative

[compose-vmagent.yml](stacks/compose-vmagent.yml) and its [sample configuration](stacks/vmagent) provide a standalone option. Use it **instead of** the installer's collector service. It requires a Podman Compose provider.

1. Copy the stack and sample directory to `/var/lib/lemongate/metrics-compose`, owned by `lemongate:lemongate`, with private directory/file permissions.
2. Edit `vmagent/args`: remote-write URL, optional username and host timezone. Remove both basic-auth lines if unused. Edit `vmagent/prometheus.yml`: native loopback address and node labels. Keep the container on the Lemonade host.
3. Create private `vmagent/api-key` and `vmagent/remote-password` files. Use the regular native API key for scraping.
4. Define `lg` from [service account setup](service-account.md#3-enable-startup-and-define-lg), then start:

```bash
lg env VMAGENT_CONFIG_DIR=/var/lib/lemongate/metrics-compose/vmagent \
  podman compose -f /var/lib/lemongate/metrics-compose/compose-vmagent.yml up -d
```

Manage this collector through Compose. Do not also enable the installer's collector; both use the same local diagnostics port. Queue data lives in the stack's named volume.

For an existing external vmagent, add an HTTPS `/metrics` job using `authorization.credentials_file` for the regular key and `tls_config.ca_file` for LemonGate's [public CA](trust.md). Use a saved hostname/IP and port, and set `follow_redirects: false`. JSON `/v1/stats` is for ad-hoc queries, not Prometheus scraping.

## Verify

On the server:

```bash
lg systemctl --user status lemongate-metrics
curl -fsS http://127.0.0.1:18429/targets
```

Check the destination Grafana datasource:

```promql
up{job="lemonade"}
lemonade_server_up{job="lemonade"}
```

Both should be `1`. A scrape 401 indicates a wrong key; an external HTTPS scrape certificate error indicates missing/stale CA trust. Remote-write authentication failures appear in `lg podman logs --tail 100 lemongate-metrics`. No ST endpoint or credentials are bundled.

The defaults follow the [node metrics stack](https://github.com/Josh5/grafana-docker-swarm/blob/master/docker-swarm-templates/docker-compose.node-metrics-collection-stack.yml), with [vmagent runtime flags](https://docs.victoriametrics.com/victoriametrics/vmagent/) written into files rather than environment variables. This collector scrapes Lemonade and itself; it needs no container-runtime socket or host exporter privileges.
