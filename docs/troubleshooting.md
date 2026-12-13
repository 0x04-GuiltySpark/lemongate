# Troubleshooting

For server commands, first define `lg` from [service account setup](service-account.md#3-enable-startup-and-define-lg). It runs Podman and user services as `lemongate` using sudo and changes to that account’s home, avoiding permission errors from your private working directory.

## Start with container logs

Use the service-account helper:

```bash
lg podman ps -a
lg podman logs --tail 100 lemongate
```

| Symptom | Check |
| --- | --- |
| Docker socket permission error | Use `lg podman logs`; Docker is a separate engine. |
| Container exits | Read its logs before deleting state or running init again. |
| Login fails | Use your chosen LemonGate browser password; the local account is selected automatically. |
| Login works, Lemonade administration fails | Enter the exact native `LEMONADE_ADMIN_API_KEY` through interactive setup; allow the exact HTTPS URL in native `allowed_origins`. |
| Backend containers missing from your `lg podman ps` | Native Lemonade runs them as its service account. |

See [interactive setup](install.md#2-run-interactive-setup). Read logs locally and redact secrets before sharing.

## Check HTTPS reachability

Wait for logs to show `serving initial configuration` and successful certificate creation. If startup or CA export is still in progress, wait a few seconds and retry. On the **server**, test an exact hostname/IP URL printed by init:

```bash
lg podman exec lemongate /usr/local/bin/lemongate export-ca > lemongate-root.crt &&
read -r -p 'HTTPS address printed by init: ' LEMONGATE_URL &&
curl -sS --fail-with-body --proto '=https' --cacert ./lemongate-root.crt \
  --connect-timeout 5 --max-time 10 "${LEMONGATE_URL%/}/ping/"
```

Expect `{"status":"ok"}` and HTTP 200. `/ping` and `/ping/` accept GET/HEAD without login and return no credentials or backend details. Ping tests the gateway only; native Lemonade may still be unavailable.

Next, [copy the public CA to the laptop through trusted SSH](trust.md#first-laptop) and repeat the same curl command there, using its local CA file and the same URL. Do not use `-k`.

| Result | Meaning / next step |
| --- | --- |
| Server ping works, laptop times out | Check server/client firewall, routing, guest Wi-Fi isolation or VLAN rules. A local request does not test LAN ingress. |
| Connection refused | Check the container is running and listening on the selected port (`sudo ss -ltnp`). |
| Name lookup fails, IP ping works | Fix [DNS/Avahi/hosts resolution](networking.md). |
| Unknown issuer / certificate mismatch | Trust the correct CA and use a configured address. This is a TLS issue, not proof of a firewall block. |
| HTTP 421 | Use an address and port configured by init. |
| Ping works but the UI/API fails | The gateway is reachable; check browser login, native keys and `allowed_origins`. |

Plain HTTP on the HTTPS port is unsupported. Keep native Lemonade/backend ports off the LAN.

## Open the HTTPS port

Run the matching section on the **server**. Use the configured port, not necessarily 8443. Keep using the firewall manager already installed; do not disable the firewall or install a second manager to troubleshoot.

### Fedora/RHEL: firewalld

Select the zone covering the intended LAN interface/source:

```bash
HTTPS_PORT=8443
sudo firewall-cmd --get-active-zones
read -r -p 'Zone covering the LAN: ' LAN_ZONE
sudo firewall-cmd --permanent --zone="$LAN_ZONE" --add-port="${HTTPS_PORT}/tcp" &&
  sudo firewall-cmd --reload
sudo firewall-cmd --zone="$LAN_ZONE" --query-port="${HTTPS_PORT}/tcp"
```

The query should print `yes`. Omitting `--zone` changes the default zone; that works only if it covers your LAN traffic. [firewalld reference](https://firewalld.org/documentation/man-pages/firewall-cmd.html).

### Ubuntu/Debian: UFW, when active

Check status, then allow the selected port from your actual LAN subnet:

```bash
HTTPS_PORT=8443
sudo ufw status verbose
read -r -p 'Allowed LAN subnet in CIDR notation: ' LAN_CIDR
sudo ufw allow proto tcp from "$LAN_CIDR" to any port "$HTTPS_PORT"
sudo ufw status numbered
```

For example, enter your real subnet in the form `192.168.1.0/24`. The allow rule applies immediately when UFW is active. An inactive UFW is not blocking the connection; investigate the active rules before enabling anything. Preserve SSH access. [Ubuntu firewall reference](https://ubuntu.com/server/docs/how-to/security/firewalls/).

### Debian/Arch: other firewall managers

Debian commonly uses nftables; Arch installations choose their firewall manager. Use the firewalld/UFW section above if that is already managing the host.

For a directly managed nftables ruleset:

```bash
sudo nft list ruleset
```

Find the existing input chain. In its maintained configuration (commonly `/etc/nftables.conf`), allow the selected HTTPS TCP port on the intended LAN before a final drop/reject. Preserve existing SSH and established-connection rules; table/chain names and policy differ between installations. Check syntax with `sudo nft -c -f /etc/nftables.conf`, then apply using the existing firewall service. Do not flush the ruleset. [Debian nftables](https://wiki.debian.org/nftables/), [Arch firewall guidance](https://wiki.archlinux.org/title/Netfilter).

After changing rules, repeat ping **from the laptop**. If it still times out, check network routing, client firewall and Wi-Fi/VLAN isolation. `.local` discovery may separately need mDNS UDP 5353 ([networking guide](networking.md)).

## Username or email at login

LemonGate selects the configured local account automatically and asks only for the browser password. No email setup is required. This account is separate from your Linux login and native API keys.

## Startup messages

| Message | Meaning |
| --- | --- |
| `server running`, `certificate obtained successfully` | Listener/certificate creation succeeded. Client access still needs checking. |
| Root trust-store installation disabled | Expected: the container cannot enrol trust on your laptop. |
| Admin endpoint or HTTP redirects disabled | Intentional configuration. |
| Caddyfile formatting warning | Cosmetic; this alone does not prevent startup. |
| Native curl connection refused / `000` just after restart | [Wait for Lemonade’s HTTP listener](linux-server.md#4-verify-native-authentication), then retry. |

Starting processes is only the first check: verify browser administration, a valid harness request, missing/wrong-key rejection and the actual GPU/backend workflow.

## Lemonade rejects the browser origin

Allow **all** saved HTTPS addresses in native Lemonade’s `allowed_origins`, as one comma-separated JSON string. A JSON array is incorrect; older versions of this guide showed one. Run `lg podman exec lemongate /usr/local/bin/lemongate origins` to read the exact list, then follow [native configuration](linux-server.md#3-keep-the-listener-local-and-allow-the-proxy-origin) and restart `lemond`. Remove any deprecated `LEMONADE_ALLOWED_ORIGINS` service environment override that shadows the file. Keep both API keys and the loopback listener.

## “Portal application not enabled” or a broken login QR image

LemonGate blocks unused AuthCrunch account-registration, recovery, support and QR routes. Open `/auth/login` for the password form, or `/` to manage Lemonade after signing in.

## Browser signs out after a few minutes

Local sessions last twelve hours from sign-in, including unattended time, and independent browsers can stay signed in together. Logging out in one browser leaves the other signed in.

## Repeated model-list 401s in Lemonade logs

When a key is first used or its verification expires, LemonGate probes `/v1/models` without credentials (expecting `401`), then with that key (expecting `200`). Verified fingerprints are held only in memory: successful upstream responses extend a 30-minute idle timeout, with mandatory revalidation after three hours. Native `401` responses remove the key immediately. Each key is verified separately; restarting clears the cache. The probe uses `User-Agent: LemonGate upstream-auth-check`; its expected 401 is separate from the actual client request, which retains the supplied bearer key. Check the client’s response status before treating these probe entries as an authentication failure.

The bundled local collector scrapes authenticated native loopback metrics directly, avoiding these probes every ten seconds. Rerun the quick installer and keep the existing forwarding settings to regenerate its configuration. Remote API calls can still produce occasional probe 401s when their key needs verification. Do not disable native authentication or silence all server errors to hide them.
