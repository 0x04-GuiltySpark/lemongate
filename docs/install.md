# Install with rootless Podman

This is the manual process. The [guided installer](../README.md#quick-start-or-upgrade) configures native Lemonade and reboot persistence for you; install the native Lemonade package before using that shortcut.

Run these steps on the Linux server, from your sudo-capable account, in one Bash terminal. Set up LemonGate first; native Lemonade comes in step 4. The container targets amd64; [binary bundles](usage.md#linux-binary-bundle) also support arm64.

## 0. Create the service account

Complete [service account setup](service-account.md), including Podman, subordinate IDs, lingering and the `lg` function. Every container command below runs as `lemongate`.

## 1. Choose credentials

Choose and save these in your password manager before setup:

| Credential | Use |
| --- | --- |
| `LEMONADE_API_KEY` | Regular key for native Lemonade and your harnesses. LemonGate does not store this key. |
| `LEMONADE_ADMIN_API_KEY` | A different admin key; enter this exact value in LemonGate setup and native Lemonade’s environment file later. |
| LemonGate browser password | A separate password, at least 16 characters, entered and confirmed during setup. |

Generate each API key with your password manager or run `openssl rand -hex 32` twice. Each must be at least 16 non-whitespace characters. If Lemonade is already installed, reuse its existing keys; update its configuration too if you deliberately change them.

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:v0.6.1
```

Change `HTTPS_PORT` now to choose another unprivileged port, such as 9443. Optionally [install Avahi](networking.md#install-avahi-on-the-server) for `.local` discovery without router DNS.

## 2. Run interactive setup

```bash
lg podman run --rm -it --network host --hostname "$SERVER_NAME" \
  -v lemongate-state:/state \
  "$IMAGE" init --port "$HTTPS_PORT" \
  --alias "https://${SERVER_NAME}.local:${HTTPS_PORT}" \
  --alias "https://${SERVER_NAME}.home.arpa:${HTTPS_PORT}"
```

Enter your chosen `LEMONADE_ADMIN_API_KEY` and browser password. Secret entry is hidden; invalid values prompt you to retry. Review the saved hostname/IP addresses and confirm. The volume is created automatically; no native Lemonade service is required yet.

LemonGate keeps the admin key privately in state and stores a browser password hash. No host `secrets` directory or `/secrets` mount is needed. Keep the state volume private and backed up. For unattended deployment, see [file-based setup](automation.md).

## 3. Start LemonGate

```bash
lg podman create --name lemongate --network host \
  -v lemongate-state:/state \
  "$IMAGE" run
lg sh -c 'mkdir -p "$HOME/.config/systemd/user"; cat > "$HOME/.config/systemd/user/lemongate.service"' <<'UNIT'
# Managed by LemonGate install.sh
[Unit]
Description=LemonGate secure Lemonade portal
[Service]
ExecStart=/usr/bin/podman start --attach lemongate
ExecStop=/usr/bin/podman stop --ignore --time 10 lemongate
Restart=always
RestartSec=5
TimeoutStopSec=30
[Install]
WantedBy=default.target
UNIT
lg systemctl --user daemon-reload
lg systemctl --user enable --now lemongate
lg podman ps -a
lg podman logs --tail 100 lemongate
```

The user service and lingering provide boot startup. If `command -v podman` differs from `/usr/bin/podman`, use that path in the unit. Wait for `serving initial configuration` and successful certificate creation. Test one exact HTTPS URL printed by init, using its public CA:

```bash
lg podman exec lemongate /usr/local/bin/lemongate export-ca > lemongate-root.crt &&
read -r -p 'HTTPS address printed by init: ' LEMONGATE_URL &&
curl -sS --fail-with-body --proto '=https' --cacert ./lemongate-root.crt \
  --connect-timeout 5 --max-time 10 "${LEMONGATE_URL%/}/ping/"
```

Expect `{"status":"ok"}`. This checks LemonGate only; the proxied Lemonade page will work after step 4. Permit the selected HTTPS TCP port through the LAN firewall ([troubleshooting](troubleshooting.md#open-the-https-port)). Use `lg podman logs`, not `docker logs`, for this container.

## 4. Install and configure native Lemonade

Follow [Linux server setup](linux-server.md):

1. Install the native package for your distribution; skip installation if already present.
2. Put the **same two API keys chosen in step 1** in `/etc/lemond.keys.env` and attach that file to `lemond` through its systemd override.
3. Use the guide’s `lg podman exec lemongate ... origins` command to print all three JSON fields together: `host`, `port` and `allowed_origins`. Merge them into native Lemonade’s active `config.json`.
4. Start/restart `lemond`, inspect its status and wait for the HTTP listener. Check that missing/wrong API keys return **401**.

Keep native/backend ports on loopback. `.local` uses Avahi; `.home.arpa` needs LAN DNS or hosts entries ([networking](networking.md)).

## 5. Trust and connect

[Trust the public CA on your laptop](trust.md#first-laptop), then open a printed HTTPS URL and enter your browser password. The local account is selected automatically. Local browser sessions last **12 hours from sign-in**, including unattended time; different browsers can stay logged in independently.

Hover over the green corner to expand the leaf and reveal **Log out of LemonGate**, or click/tap it. Keyboard users can Tab to the leaf, press Enter to open its menu and Escape to close it.

Open `/_lemongate/connect` on the same HTTPS address for the CA fingerprint and API URL. Supply regular `LEMONADE_API_KEY` to your harness ([harness setup](trust.md#connect-a-harness)).

## Reconfigure

The quick installer upgrades/reinstalls and keeps your settings. To change the browser password, admin key or HTTPS addresses, first [back up state](upgrades.md#1-back-up), define `lg` from [service account setup](service-account.md#3-enable-startup-and-define-lg), then run:

```bash
IMAGE=$(lg podman inspect --format '{{.Image}}' lemongate)
lg systemctl --user stop lemongate
lg podman run --rm -it --network host -v lemongate-state:/state "$IMAGE" init
lg systemctl --user start lemongate
```

Press Enter to keep a current value. Confirm to save; cancel leaves configuration unchanged. Users and CA are retained. Keep the volume used by your installation if it differs from `lemongate-state`.

If changing the admin key, set the same `LEMONADE_ADMIN_API_KEY` in `/etc/lemond.keys.env`. The regular harness key is configured only as `LEMONADE_API_KEY` in that file. If changing addresses, update native `allowed_origins`, the firewall and harness URLs ([native configuration](linux-server.md)). Restart `lemond` after changing its settings. A browser password change needs no native Lemonade changes.

For address-only changes without prompts, use [`configure`](usage.md#change-hostname-ip-or-port). Binary installs use `/opt/lemongate/current/bin/lemongate init --state /var/lib/lemongate/.local/share/lemongate/state` through `lg` while the service is stopped.

## Deployment notes

- `--port` controls host-network listeners; `-p` does not change them.
- Browser sessions are separate for each configured hostname/IP origin.
- Rootless Podman maps container UID 0 to the `lemongate` host account. No privileged mode or runtime socket is required.
- Other options: [rootful Docker](usage.md#rootful-docker), [Compose](usage.md#compose), [native binaries](usage.md#linux-binary-bundle).
