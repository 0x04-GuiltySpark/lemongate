# Monitor Lemonade with vmagent

LemonGate forwards Lemonade's native Prometheus endpoint at **`/metrics`**. Scrapes require the regular `LEMONADE_API_KEY`; keep the administrator key on the server. Model discovery and JSON inference stats accept `/v1/` and `/api/v1/` prefixes. Management remains browser-only.

On the vmagent host, provision the [public CA](trust.md) and a private file containing the regular API key. Mount both files into vmagent if it runs in a container; use the paths **inside that container** below.

Add this job to the file selected by `-promscrape.config`:

```yaml
scrape_configs:
  - job_name: lemonade
    scheme: https
    metrics_path: /metrics
    scrape_interval: 15s
    scrape_timeout: 10s
    follow_redirects: false
    authorization:
      type: Bearer
      credentials_file: /etc/vmagent/secrets/lemonade-api-key
    tls_config:
      ca_file: /etc/vmagent/certs/lemongate-root.crt
    static_configs:
      - targets: ['YOUR_SERVER_NAME_OR_IP:8443']
```

Use an address saved by LemonGate setup and its configured port. Keep TLS verification enabled. Replace the CA file if you deliberately replace the gateway state; ordinary upgrades retain it. The scrape key is an inference key, not a separately scoped monitoring credential.

Keep vmagent's existing ST remote-write URL and authentication. The scrape job controls collection from LemonGate; remote-write settings control delivery to your metrics backend. Grafana queries that backend rather than scraping LemonGate directly. No ST endpoint or collector credentials are bundled with this project.

Confirm the job is healthy in vmagent's `/targets` page. In the destination Prometheus-compatible datasource, check:

```promql
up{job="lemonade"}
lemonade_server_up{job="lemonade"}
```

Both should be `1`. A 401 indicates a missing/wrong scrape key; a certificate error indicates missing or stale CA trust. `/v1/stats` is JSON for ad-hoc queries; vmagent scrapes `/metrics` instead.

References: [Lemonade metrics](https://lemonade-server.ai/docs/api/lemonade/#get-metrics), [vmagent scrape configuration](https://docs.victoriametrics.com/victoriametrics/sd_configs/#http-api-client-options).
