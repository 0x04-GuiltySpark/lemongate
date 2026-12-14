# Troubleshooting

## Start with container logs

From your normal server account, open a terminal as `lemongate`. Skip this step if you are already in that account:

```bash
sudo -H -u lemongate env \
  XDG_RUNTIME_DIR="/run/user/$(id -u lemongate)" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$(id -u lemongate)/bus" \
  bash -c 'cd "$HOME" && exec bash'
```

Copy the commands below into that new terminal. Run `exit` when finished to return to your normal account.

```bash
systemctl --user status lemongate
podman ps -a
podman logs --tail 100 lemongate
```

| Problem | Check |
| --- | --- |
| Container exits | Read the logs before changing or deleting state. |
| Browser login fails | Use the separate LemonGate browser password. |
| Lemonade administration fails | Check the admin key matches native Lemonade and the HTTPS address is in `allowed_origins`. |
| API returns 401 | Check the regular Lemonade API key. |
| API returns 403 | The route may require browser administration; use the API Console. |
| Backend containers are missing | Lemonade runs its backends under its own service account, separately from LemonGate. |

## Check HTTPS reachability

Still in the `lemongate` terminal, wait for startup to finish, then test a URL printed by setup:

```bash
podman exec lemongate /usr/local/bin/lemongate export-ca > "$HOME/lemongate-root.crt"
read -r -p 'LemonGate HTTPS address: ' LEMONGATE_URL
curl --fail-with-body --cacert "$HOME/lemongate-root.crt" \
  --connect-timeout 5 --max-time 10 "${LEMONGATE_URL%/}/ping/"
```

Expect `{"status":"ok"}`. This checks the proxy, not native Lemonade. Repeat from your laptop after [downloading the public CA from the browser](trust.md#set-up-a-harness-from-the-menu).

| Result | Next step |
| --- | --- |
| Works on server, times out on laptop | Check the server firewall, routing and guest Wi-Fi/VLAN isolation. |
| Connection refused | Check the service and configured HTTPS port. |
| IP works, hostname fails | Check [DNS or Avahi](networking.md). |
| Unknown issuer or certificate mismatch | Trust the right CA and use a configured address. |
| Ping works, Lemonade does not | Check the native service, keys and allowed origins. |

## Open the HTTPS port

Use your **normal server account** for firewall commands. If you opened a LemonGate terminal above, leave it with `exit` first.

Use your configured HTTPS port below. Keep native Lemonade's port private.

### Fedora/RHEL: firewalld

Choose the zone attached to your LAN:

```bash
HTTPS_PORT=8443
sudo firewall-cmd --get-active-zones
read -r -p 'LAN firewall zone: ' LAN_ZONE
sudo firewall-cmd --permanent --zone="$LAN_ZONE" --add-port="${HTTPS_PORT}/tcp"
sudo firewall-cmd --reload
```

### Ubuntu/Debian: UFW, when active

```bash
HTTPS_PORT=8443
sudo ufw status
read -r -p 'LAN subnet, e.g. 192.168.1.0/24: ' LAN_CIDR
sudo ufw allow proto tcp from "$LAN_CIDR" to any port "$HTTPS_PORT"
```

For nftables or another firewall, allow that TCP port from your LAN in its existing configuration. See [Debian nftables](https://wiki.debian.org/nftables/) or [Arch firewall guidance](https://wiki.archlinux.org/title/Netfilter).

## Lemonade rejects the browser origin

Add every saved LemonGate HTTPS address to native Lemonade's `allowed_origins`, then restart `lemond`. Follow the [native configuration steps](linux-server.md#3-keep-the-listener-local-and-allow-the-proxy-origin).

## Occasional 401 entries in Lemonade's logs

LemonGate checks new or expired client keys by first requesting `/v1/models` without a key, expecting 401. These checks identify themselves as `LemonGate upstream-auth-check`. A successful client request can therefore coincide with a probe 401; check the client's actual response before changing its key.

## Export the CA over SSH (fallback)

**The normal setup is the browser’s green corner leaf → Connect a harness → Download CA certificate.** Use these shell commands only if you prefer SSH, cannot use the browser, or need an independent fingerprint check.

From your **normal sudo-capable server account**, export the public certificate to your home directory. This command runs Podman as `lemongate`; it needs no shell helper:

```bash
sudo -H -u lemongate env \
  XDG_RUNTIME_DIR="/run/user/$(id -u lemongate)" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$(id -u lemongate)/bus" \
  sh -c 'cd "$HOME" && exec podman exec lemongate /usr/local/bin/lemongate export-ca' \
  > "$HOME/lemongate-root.crt"
openssl x509 -in "$HOME/lemongate-root.crt" -noout -fingerprint -sha256
```

For a binary installation, replace the export command with:

```bash
sudo -H -u lemongate /opt/lemongate/current/bin/lemongate export-ca \
  --state /var/lib/lemongate/.local/share/lemongate/state > "$HOME/lemongate-root.crt"
openssl x509 -in "$HOME/lemongate-root.crt" -noout -fingerprint -sha256
```

On the **laptop**, copy it using the same SSH account that exported it:

```bash
read -r -p 'SSH user@server: ' SSH_SERVER
scp "${SSH_SERVER}:lemongate-root.crt" ./lemongate-root.crt
openssl x509 -in ./lemongate-root.crt -noout -fingerprint -sha256
```

Compare the fingerprint with the server before trusting it. Share only this public certificate, never the private state directory. Continue with [system and browser trust](trust.md#system-and-browser-trust).
