# Usage and recovery

For server Podman and binary commands, complete [service account setup](service-account.md) and define `lg` first. Host setup requires sudo; gateway processes run as `lemongate`.

## Linux binary bundle

Download the matching archive and `SHA256SUMS` from the same [release](https://github.com/0x04-GuiltySpark/lemongate/releases). Verify before extracting:

```bash
read -r -p 'Release tag downloaded (from the Releases page): ' RELEASE_TAG
BUNDLE="lemongate_${RELEASE_TAG#v}_linux_amd64"
sha256sum --ignore-missing --check SHA256SUMS
tar -xzf "$BUNDLE.tar.gz"
cd "$BUNDLE"
```

Keep the three executables together. Install the verified bundle under `/opt/lemongate/current`, then initialise private state as the service account:

```bash
sudo install -d -m 755 /opt/lemongate
sudo cp -a "$PWD" "/opt/lemongate/bundle-${RELEASE_TAG}"
sudo ln -sfn "/opt/lemongate/bundle-${RELEASE_TAG}" /opt/lemongate/current
sudo chown -R root:root "/opt/lemongate/bundle-${RELEASE_TAG}"
sudo chmod -R a+rX "/opt/lemongate/bundle-${RELEASE_TAG}"
lg mkdir -p /var/lib/lemongate/.local/share/lemongate
HTTPS_PORT=8443
lg /opt/lemongate/current/bin/lemongate init \
  --state /var/lib/lemongate/.local/share/lemongate/state --port "$HTTPS_PORT"
lg sh -c 'mkdir -p "$HOME/.config/systemd/user"; cat > "$HOME/.config/systemd/user/lemongate.service"' <<'UNIT'
# Managed by LemonGate install.sh
[Unit]
Description=LemonGate secure Lemonade portal
[Service]
ExecStart=/opt/lemongate/current/bin/lemongate run --state /var/lib/lemongate/.local/share/lemongate/state
Restart=always
RestartSec=5
TimeoutStopSec=30
[Install]
WantedBy=default.target
UNIT
sudo install -d -m 700 /etc/lemongate
printf 'binary\n' | sudo tee /etc/lemongate/install-method >/dev/null
lg systemctl --user daemon-reload
lg systemctl --user enable --now lemongate
```

Lingering from service-account setup provides boot startup. The guided installer recognises this layout for future binary upgrades. Never expose a second Lemonade listener just to make the proxy work.

## Compose

The checked-in `compose.yml` is a single-service example for native Linux. Set the server hostname, run interactive setup into the same Compose volume, then start:

```bash
export SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
docker compose run --rm lemongate init --port "$HTTPS_PORT" \
  --alias "https://${SERVER_NAME}.local:${HTTPS_PORT}" \
  --alias "https://${SERVER_NAME}.home.arpa:${HTTPS_PORT}"
docker compose up -d
docker compose logs --tail 50
```

Host networking means `ports:` mappings do not apply. Permit the selected HTTPS port in the server firewall, but keep Lemonade and its backend listeners on loopback. Docker Desktop and Podman machine networking differ from native Linux; those configurations require separate validation.

## Rootful Docker

This optional Docker example uses a separate deployment method and is not managed by the rootless installer. Run with your host UID and a dedicated state directory for private state without running as container root:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
mkdir -p state
chmod 700 state
docker run --rm -it --network host --hostname "$SERVER_NAME" --user "$(id -u):$(id -g)" \
  -v "$PWD/state:/state" \
  ghcr.io/0x04-guiltyspark/lemongate:latest init --port "$HTTPS_PORT"
docker run -d --name lemongate --restart unless-stopped --network host \
  --user "$(id -u):$(id -g)" \
  -v "$PWD/state:/state" \
  ghcr.io/0x04-guiltyspark/lemongate:latest run
```

Add the appropriate SELinux label on Fedora. Keep state and secrets private; do not make them world-readable to solve ownership errors.

## Change hostname, IP or port

First [back up state](upgrades.md#1-back-up). Initialisation discovers addresses once and saves them; ordinary restarts do not silently add new interfaces or DHCP addresses. To refresh discovery or change the port while retaining users and CA:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=9443
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:latest
lg systemctl --user stop lemongate &&
  lg podman run --rm --network host --hostname "$SERVER_NAME" \
    -v lemongate-state:/state \
    "$IMAGE" configure --auto --port "$HTTPS_PORT"
```

`--auto` replaces all saved aliases with the discovered short hostname and optional IP. To retain `.local`, `.home.arpa` or other custom names, use [explicit name reconfiguration](networking.md#add-names-to-an-existing-installation) instead.

`configure` refuses to write while LemonGate owns the runtime lock. Update native Lemonade’s `allowed_origins` and restart its service to match the new addresses, adjust the firewall and harness URLs, then run `lg systemctl --user start lemongate`. The existing container must already use the upgraded image. Validation and lock failures leave the previous configuration intact; inspect any reported I/O failure before restarting. Use interactive `init` instead when changing credentials; it preserves existing identity state.

For explicit addresses, use `--origin` and repeatable `--alias` instead of `--auto`. The port in each URL controls its listener; aliases may share a port or use different ports. This example derives a custom DNS name from the server hostname and uses a deliberate LAN IP override:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=9443
read -r -p 'Server LAN IPv4 address: ' SERVER_IP
lg podman run --rm --network host -v lemongate-state:/state \
  "$IMAGE" configure \
  --origin "https://lemonade.${SERVER_NAME}.home.arpa:${HTTPS_PORT}" \
  --alias "https://${SERVER_IP}:${HTTPS_PORT}"
```

Run this with LemonGate stopped. Configure the DNS record on your LAN separately.

| Option | Behaviour |
| --- | --- |
| `--alias` | Replaces the full alias list; include every alias to retain. |
| No `--alias` | Keeps saved aliases. |
| `--clear-aliases` | Removes saved aliases. |
| Explicit `--origin`/`--alias` | Include ports in the URLs; do not combine with `--port`. |

New installations accept the same explicit syntax with `init`. Aliases require internal TLS (the default). Clients keep trusting the same CA, which issues certificates for the new addresses.

## OAuth and configuration

Local password login is the default. Register an OAuth application with this callback (substitute your public hostname):

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
printf 'https://%s:%s/auth/oauth2/external/authorization-code-callback\n' "$SERVER_NAME" "$HTTPS_PORT"
```

Register a callback for every origin on which you want provider login, if your provider permits it. Local password login works independently through each configured origin. Provider callback policy and private-IP restrictions still apply; real-provider qualification remains required.

Add this field to the private state's `config.json`, retaining the existing fields, and restart:

```json
"federation": {
  "driver": "gitlab",
  "issuer": "https://gitlab.com",
  "client_id": "YOUR_APPLICATION_ID",
  "client_secret_file": "/secrets/gitlab-client-secret",
  "allowed_subjects": ["YOUR_IMMUTABLE_OIDC_SUBJECT"]
}
```

For GitLab, select the `openid`, `email` and `profile` application scopes and use your numeric user ID as the subject string ([GitLab OIDC reference](https://docs.gitlab.com/integration/openid_connect_provider/)).

For another OIDC provider, use `"driver": "generic"` and its issuer URL.

- Mount the client secret as a private file, at least 16 characters long.
- Allow only your account’s immutable `sub` from that issuer. Email addresses/usernames are not accepted; `allowed_emails` is rejected.
- Provider roles are discarded before LemonGate grants administrator access.
- Match the callback, issuer and TLS certificates exactly. Local login remains available.
- Verify allowed and unauthorised accounts before exposing provider login.

Federation passes signed synthetic OIDC tests, including hostile email/role/origin claims. Real GitLab/provider qualification is still required.

## Container archive fallback

Releases also include a checksummed Linux amd64 container archive. This works if registry access is unavailable:

```bash
# Download the release image archive and SHA256SUMS first.
sha256sum --ignore-missing --check SHA256SUMS
read -r -p 'Release tag downloaded: ' RELEASE_TAG
lg podman load < "lemongate_${RELEASE_TAG#v}_linux_amd64_image.tar.gz"
lg podman tag "ghcr.io/0x04-guiltyspark/lemongate:${RELEASE_TAG}" \
  ghcr.io/0x04-guiltyspark/lemongate:latest
```

Then follow the [normal installation commands](install.md). The archive contains the same versioned image, not a separate installation method.

## API Console

Open the green corner leaf → **API Console**. The horizontal rule separates it from logout. Choose a preset, edit the native API path/JSON and select **Send request**. Speech responses include playback and download; JSON and native errors appear with their HTTP status.

Alias presets list, create/update and remove stable model names. Replace `ALIAS_NAME` and `MODEL_NAME` before sending. **Alias request schema** shows the native alias parameters/examples; **API routes and schemas** displays the running server’s full route catalogue as JSON. The console also links to Lemonade’s written API reference. On wide screens, the quick-reference pane sits beside the request editor; on smaller screens it appears below. It follows the current method/path, or you can search and browse endpoints independently. **Refresh** reloads the running server’s catalogue; reference errors do not disable requests.

Requests use your browser’s **administrator session**; no API key is needed, and the server-held admin key is not sent to JavaScript. External destinations and login routes are unavailable. Destructive operations ask for confirmation. **Cancel** stops waiting; it does not undo an action the server already completed. Drafts stay in the current page only; responses and audio are cleared on close.

The console supports buffered responses: 1 MiB request JSON, 2 MiB text responses and 32 MiB audio/binary responses. Streaming is not supported yet. For Kokoro, use **Generate speech** and put `voice` in the speech request; the console does not change which persistent model options Lemonade accepts.

## Keys and sessions

- Set both native Lemonade keys. The regular key protects inference; the distinct admin key stays on the server and supplies browser administration.
- Put only the regular key in the harness's secret/environment configuration. LemonGate forwards it for Lemonade to validate and never substitutes an administrator credential.
- A native regular key may have broader privileges inside Lemonade. LemonGate's method/path policy narrows remote machine access to inference/discovery; explicit management and MCP remain browser-only.
- Rotate the regular key in Lemonade and update harnesses. Do not assume Lemonade supplies independent per-device keys.
- Rotate the server-side admin key in native Lemonade, then rerun interactive setup with that exact value and restart the proxy. Browser password updates also take effect on the next start. Follow the release's session-expiry/logout contract; access JWTs and browser cookies last twelve hours from sign-in; signing out affects only the current browser; deleting browser cookies on logout does not revoke a copied token before its expiry. Established WebSockets are not retroactively revoked by cookie deletion; close them when ending an admin session.

## Back up and upgrade

Follow [upgrade and recovery](upgrades.md) for backup, replacement and rollback commands. Keep the state and any external secrets; interactive setup can safely update the stopped installation.

## Compatibility limits

The initial release is a Lemonade-only gateway. It does not install Lemonade, models, GPU runtimes or host packages. Browser/API behaviour depends on the supported Lemonade and AuthCrunch versions; unknown machine routes are denied rather than automatically exposed.

Integration tests use controlled upstreams to verify routing, authentication boundaries and streams. Actual GitLab federation, model/backend installation, hardware-backed inference and each harness's complete deployment must be checked on the first real server. [Login and logout screenshots](screenshots/README.md) show the native UI; model/backend administration and harness captures are still to follow.
