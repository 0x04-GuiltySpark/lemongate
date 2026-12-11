# Troubleshooting

## Start with container logs

Run as the same user who created the rootless container:

```bash
podman ps -a
podman logs --tail 100 lemongate
```

| Symptom | Check |
| --- | --- |
| Docker socket permission error | Use `podman logs`; Docker is a separate engine. |
| Container exits | Read its logs before deleting state or running init again. |
| Login fails | Use user `admin` and your chosen LemonGate browser password. |
| Login works, Lemonade administration fails | Enter the exact native `LEMONADE_ADMIN_API_KEY` through interactive setup; allow the exact HTTPS URL in native `allowed_origins`. |
| Backend containers missing from your `podman ps` | Native Lemonade runs them as its service account. |

See [interactive setup](install.md#2-run-interactive-setup). Read logs locally and redact secrets before sharing.

## Browser cannot connect

Open a configured HTTPS URL, including its selected port. Plain HTTP on that port and unconfigured hostnames/IPs are rejected.

First test on the **server**, using the hostname/port selected during setup:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
podman exec lemongate /usr/local/bin/lemongate export-ca > lemongate-root.crt
curl --cacert ./lemongate-root.crt \
  --resolve "${SERVER_NAME}:${HTTPS_PORT}:127.0.0.1" \
  -I "https://${SERVER_NAME}:${HTTPS_PORT}/"
```

Expect a redirect to login.

| Result on the laptop | Next step |
| --- | --- |
| Name cannot resolve | Check [LAN DNS, Avahi or hosts entries](networking.md). IP access needs no DNS. |
| Timeout, but server test works | Check routing and the active LAN firewall zone permits the chosen HTTPS TCP port. |
| Unknown certificate issuer | [Trust the exported public CA](trust.md#first-laptop). |
| Certificate name mismatch | Use a hostname/IP configured in LemonGate. |

Keep native Lemonade/backend ports off the LAN. Preserve the exact browser/curl error if the problem continues.

## Startup messages

| Message | Meaning |
| --- | --- |
| `server running`, `certificate obtained successfully` | Listener/certificate creation succeeded. Client access still needs checking. |
| Root trust-store installation disabled | Expected: the container cannot enrol trust on your laptop. |
| Admin endpoint or HTTP redirects disabled | Intentional configuration. |
| Caddyfile formatting warning | Cosmetic; this alone does not prevent startup. |
| Native curl connection refused / `000` just after restart | [Wait for Lemonade’s HTTP listener](linux-server.md#4-verify-authentication-before-starting-lemongate), then retry. |

Starting processes is only the first check: verify browser administration, a valid harness request, missing/wrong-key rejection and the actual GPU/backend workflow.
