# Install with rootless Podman

Run these steps on the Linux server, as your normal user, in one Bash terminal. The container targets amd64; [binary bundles](usage.md#linux-binary-bundle) also support arm64.

## 1. Prepare native Lemonade

Complete [native Linux setup](linux-server.md) first:

- Bind Lemonade to `127.0.0.1:13305`.
- Set distinct `LEMONADE_API_KEY` and `LEMONADE_ADMIN_API_KEY` values in its service environment.
- Check status and wait for the listener; an anonymous `/v1/models` request must return **401**.

Optionally [install Avahi](networking.md#install-avahi-on-the-server) for `.local` discovery without router DNS.

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:v0.3.4
```

Change `HTTPS_PORT` before continuing to use another unprivileged port, such as 9443.

## 2. Run interactive setup

```bash
podman run --rm -it --network host --hostname "$SERVER_NAME" \
  -v lemongate-state:/state \
  "$IMAGE" init --port "$HTTPS_PORT" \
  --alias "https://${SERVER_NAME}.local:${HTTPS_PORT}" \
  --alias "https://${SERVER_NAME}.home.arpa:${HTTPS_PORT}"
```

The named state volume is created automatically if needed. Review the addresses and enter these secrets when prompted. Secret entry is hidden; invalid values prompt you to retry before anything is saved.

| Prompt | Value |
| --- | --- |
| Native `LEMONADE_ADMIN_API_KEY` | The **exact existing value** from native Lemonade, at least 16 non-whitespace characters. |
| LemonGate browser password | A **new, separate password** for browser user `admin`, at least 16 characters; confirm it when asked. |

If the native key is too short, change it on native Lemonade first, then enter that same value here. Harnesses use regular `LEMONADE_API_KEY`; neither API key is the browser password.

LemonGate stores the admin credential privately inside the state volume and stores a browser password hash. No host `secrets` directory or `/secrets` mount is needed. Keep the state volume private and backed up. For unattended deployment, see [file-based setup](automation.md).

Init prints the saved HTTPS URLs: the server name, optional default-interface IPv4, and the `.local`/`.home.arpa` aliases above. With no suitable IPv4, only name URLs are saved. Check the address on VPN/multihomed hosts; [explicit addresses](usage.md#change-hostname-ip-or-port) are also supported.

## 3. Allow the addresses in Lemonade

Copy the complete `Lemonade allowed_origins:` value printed by setup into native Lemonade’s `config.json` as a **quoted comma-separated string**, then restart its service ([JSON configuration](linux-server.md#3-keep-the-listener-local-and-allow-the-proxy-origin)).

Permit the selected HTTPS TCP port through the LAN firewall. Keep native/backend ports on loopback. Avahi resolves `.local`; `.home.arpa` requires LAN DNS or hosts entries. See [networking](networking.md).

## 4. Start LemonGate

```bash
podman run -d --name lemongate --restart unless-stopped --network host \
  -v lemongate-state:/state \
  "$IMAGE" run
podman ps -a
podman logs --tail 100 lemongate
```

Wait for `serving initial configuration` and successful certificate creation in the logs. Then test HTTPS on the **server** using one exact URL printed by init (IP or hostname):

```bash
podman exec lemongate /usr/local/bin/lemongate export-ca > lemongate-root.crt &&
read -r -p 'HTTPS address printed by init: ' LEMONGATE_URL &&
curl -sS --fail-with-body --proto '=https' --cacert ./lemongate-root.crt \
  --connect-timeout 5 --max-time 10 "${LEMONGATE_URL%/}/ping/"
```

Expect `{"status":"ok"}` without a login. This checks LemonGate’s HTTPS listener, not native Lemonade or inference. For laptop timeouts after this succeeds, follow [firewall troubleshooting](troubleshooting.md#open-the-https-port).

Use the same user and Podman engine throughout. `docker logs` cannot inspect this container. [Troubleshooting](troubleshooting.md).

## 5. Trust and connect

[Export and trust the public CA](trust.md#first-laptop), then open a printed HTTPS URL and enter your chosen **LemonGate browser password**. The local account is selected automatically; no username entry is needed. Your Linux password and native API keys are separate credentials. If external sign-in is configured, choose **Use password** or the provider button.

Sign-in opens Lemonade directly. Hover over the green corner to expand the leaf and reveal **Log out of LemonGate**, or click/tap to open the menu. Keyboard users can Tab to the leaf, press Enter to open its menu and Escape to close it.

Open `/_lemongate/connect` on the same HTTPS address for **Connect a harness**, with the API URL and CA instructions. Supply regular `LEMONADE_API_KEY` to the harness. [Harness setup](trust.md#connect-a-harness).

## Run setup again

Stop the service, repeat the interactive setup command from step 2, then start it:

```bash
podman stop lemongate
# Repeat the podman run --rm -it ... init command above.
podman start lemongate
```

On reruns, Enter keeps current settings/credentials where available. Supplied flags update their settings; confirm the summary to save. CA, signing identity, other users and federation configuration are retained. Cancel before saving to leave existing configuration unchanged. Setup refuses to change state while the service runs.

If upgrading an older installation, follow [migration](upgrades.md#migrate-from-external-secret-files) before removing its secret mount.

## Deployment notes

- `--port` controls host-network listeners; `-p` and image `EXPOSE` metadata do not change them.
- Aliases use the default internal CA; browser sessions are separate per origin.
- Rootless Podman maps container UID 0 to your normal host user. No privileged mode or runtime socket is required.
- Other options: [rootful Docker](usage.md#rootful-docker), [Compose](usage.md#compose), [native binaries](usage.md#linux-binary-bundle).
