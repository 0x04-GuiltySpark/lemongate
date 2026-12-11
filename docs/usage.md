# Usage and recovery

## Linux binary bundle

Download the matching archive and `SHA256SUMS` from the same [release](https://github.com/0x04-GuiltySpark/lemongate/releases). Verify before extracting:

```bash
sha256sum --ignore-missing --check SHA256SUMS
tar -xzf lemongate_0.2.0_linux_amd64.tar.gz
cd lemongate_0.2.0_linux_amd64
```

Keep the three executables together. Create the private secret files as shown in the README, then initialise and run as an unprivileged account:

```bash
HTTPS_PORT=8443
bin/lemongate init --state ./state --port "$HTTPS_PORT" \
  --admin-key-file /absolute/path/to/lemonade-admin-key \
  --password-file /absolute/path/to/portal-password
bin/lemongate run --state ./state \
  --authcrunch "$PWD/bin/authcrunch" \
  --adapter "$PWD/bin/lemongate-adapter"
```

Use your preferred service supervisor for a persistent native installation. Never expose a second Lemonade listener just to make the proxy work.

## Compose

The checked-in `compose.yml` is a single-service example for native Linux. Adjust the public hostname during the one-time initialisation described in the README before starting:

```bash
docker compose up -d
docker compose logs --tail 50
```

Host networking means `ports:` mappings do not apply. Permit the selected HTTPS port in the server firewall, but keep Lemonade and its backend listeners on loopback. Docker Desktop and Podman machine networking differ from native Linux; those configurations require separate validation.

## Rootful Docker

Run with your host UID and a dedicated state directory so the service can read your private secret files without running as container root:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
mkdir -p state
chmod 700 state
docker run --rm --network host --hostname "$SERVER_NAME" --user "$(id -u):$(id -g)" \
  -v "$PWD/state:/state" -v "$PWD/secrets:/secrets:ro" \
  ghcr.io/0x04-guiltyspark/lemongate:v0.2.0 init --port "$HTTPS_PORT" \
  --admin-key-file /secrets/lemonade-admin-key \
  --password-file /secrets/portal-password
docker run -d --name lemongate --restart unless-stopped --network host \
  --user "$(id -u):$(id -g)" \
  -v "$PWD/state:/state" -v "$PWD/secrets:/secrets:ro" \
  ghcr.io/0x04-guiltyspark/lemongate:v0.2.0 run
```

Add the appropriate SELinux label on Fedora. Keep state and secrets private; do not make them world-readable to solve ownership errors.

## Change hostname, IP or port

Upgrade the running installation to v0.2.0 or later first, then back up state as described below. Initialisation discovers addresses once and saves them; ordinary restarts do not silently add new interfaces or DHCP addresses. To refresh discovery or change the port while retaining users and CA:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=9443
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:v0.2.0
podman stop lemongate &&
  podman run --rm --network host --hostname "$SERVER_NAME" \
    -v lemongate-state:/state \
    "$IMAGE" configure --auto --port "$HTTPS_PORT"
```

`--auto` replaces all saved aliases with the discovered short hostname and optional IP. To retain `.local`, `.home.arpa` or other custom names, use [explicit name reconfiguration](linux-server.md#add-the-names-to-an-existing-lemongate-installation) instead.

`configure` refuses to write while LemonGate owns the runtime lock. Update native Lemonade’s `allowed_origins` and restart its service to match the new addresses, adjust the firewall and harness URLs, then run `podman start lemongate`. The existing container must already use the upgraded image. Validation and lock failures leave the previous configuration intact; inspect any reported I/O failure before restarting. Do not run `init` again.

For explicit addresses, use `--origin` and repeatable `--alias` instead of `--auto`. The port in each URL controls its listener; aliases may share a port or use different ports. This example derives a custom DNS name from the server hostname and uses a deliberate LAN IP override:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=9443
read -r -p 'Server LAN IPv4 address: ' SERVER_IP
podman run --rm --network host -v lemongate-state:/state \
  "$IMAGE" configure \
  --origin "https://lemonade.${SERVER_NAME}.home.arpa:${HTTPS_PORT}" \
  --alias "https://${SERVER_IP}:${HTTPS_PORT}"
```

Run this with LemonGate stopped. Configure that derived DNS name on your LAN; it does not become resolvable just because it appears in the proxy configuration. `--alias` replaces the full alias list, so include every alias you want to retain. Omitting it retains aliases; `--clear-aliases` explicitly removes them. For a new installation, `init --origin ... --alias ...` accepts the same explicit address syntax. Do not combine `--port` with explicit origins; include ports in the URLs instead. Aliases require `--tls internal` (the default), and only configured addresses are served. Trust the existing public CA on clients; certificates for newly configured addresses are issued under that same CA.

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

For another OIDC provider, use `"driver": "generic"` and its issuer URL. Mount the client secret as a private file (at least 16 characters). Only explicitly allowed immutable OIDC subjects receive LemonGate administrator access. Use the subject (`sub`) for your account from the configured issuer, not an email address or username. GitLab is connected through its OIDC interface so the subject remains immutable; `allowed_emails` is rejected. Provider-supplied roles are discarded before LemonGate grants its own role. Verify member and nonmember logins against your provider before exposing the service. The callback, issuer and TLS certificates must match exactly. Local login remains available. Federation is tested against a signed synthetic OIDC issuer, including hostile email/role/origin claims. Real GitLab/provider qualification remains part of the first deployment.

## Container archive fallback

Releases also include a checksummed Linux amd64 container archive. This works if registry access is unavailable:

```bash
# Download the release image archive and SHA256SUMS first.
sha256sum --ignore-missing --check SHA256SUMS
podman load -i lemongate_0.2.0_linux_amd64_image.tar.gz
```

Then use the README's normal image name and commands. The archive contains the same versioned image, not a separate installation method.

## Keys and sessions

- Set both native Lemonade keys. The regular key protects inference; the distinct admin key stays on the server and supplies browser administration.
- Put only the regular key in the harness's secret/environment configuration. LemonGate forwards it for Lemonade to validate and never substitutes an administrator credential.
- A native regular key may have broader privileges inside Lemonade. LemonGate's method/path policy narrows remote machine access to inference/discovery; explicit management and MCP remain browser-only.
- Rotate the regular key in Lemonade and update harnesses. Do not assume Lemonade supplies independent per-device keys.
- Rotate the server-side admin key and restart the proxy using the new secret file. Follow the release's session-expiry/logout contract; access JWTs last at most five minutes; deleting browser cookies on logout does not revoke a copied token before its expiry. Established WebSockets are not retroactively revoked by cookie deletion; close them when ending an admin session.

## Back up and upgrade

LemonGate does not update itself. Choose an explicit published release tag, read that release’s compatibility/migration notes, and use the [README upgrade commands](../README.md#upgrade-with-podman). Recreating the container with the same state and secret mounts retains users, configuration and the CA; normal certificate renewal does not require re-enrolling clients. Do not reinitialise state or prune the previous image before verification.

### Back up before replacement

Run as the user who owns the rootless container, from the installation directory containing `secrets`. These commands are for the README’s named volume; adapt them for a bind-mounted state directory. Include any additional private files referenced by your configuration. Backups contain passwords, session material and CA private keys: keep them in access-controlled storage, never in GitHub.

```bash
umask 077
BACKUP="$HOME/lemongate-backups/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$BACKUP" &&
  podman inspect --format '{{.Image}}' lemongate > "$BACKUP/previous-image.txt" &&
  podman stop lemongate &&
  podman volume export --output "$BACKUP/state.tar" lemongate-state &&
  tar -czf "$BACKUP/secrets.tar.gz" secrets &&
  tar -tf "$BACKUP/state.tar" > /dev/null &&
  tar -tzf "$BACKUP/secrets.tar.gz" > /dev/null &&
  podman start lemongate
```

Continue only if every command succeeded. The backup is taken with the service stopped; if an export/check fails, resolve it before replacement and use `podman start lemongate` to resume the unchanged service. Store the backup location privately. These [Podman volume exports](https://docs.podman.io/en/latest/markdown/podman-volume-export.1.html) include the complete state, rather than only its JSON configuration.

After replacement, check container logs, browser login, a valid harness request and rejection of a missing/wrong API key. Keep the backup and previous image until those checks pass. The native Lemonade service is upgraded separately using its distribution’s package procedure.

### Rollback

For an upgrade whose release notes explicitly confirm backward-compatible state, stop and remove the new container, then repeat the README’s `podman run` command using the image ID recorded in `previous-image.txt`. Reuse the same volume and secrets.

If state was migrated, or compatibility is uncertain, restore the pre-upgrade snapshot to a **new volume**, preserving the failed state for diagnosis. Stop the new container first. Set `BACKUP` to the directory created above, then:

```bash
OLD_IMAGE=$(cat "$BACKUP/previous-image.txt")
RESTORE_VOLUME="lemongate-restored-$(date -u +%Y%m%dT%H%M%SZ)"
RESTORE_DIR="$BACKUP/restored"
mkdir -m 700 "$RESTORE_DIR" &&
  tar -xzf "$BACKUP/secrets.tar.gz" -C "$RESTORE_DIR" &&
  podman stop lemongate &&
  podman rm lemongate &&
  podman volume create "$RESTORE_VOLUME" &&
  podman volume import "$RESTORE_VOLUME" "$BACKUP/state.tar" &&
  podman run -d --name lemongate --restart unless-stopped --network host \
    -v "$RESTORE_VOLUME:/state" \
    -v "$RESTORE_DIR/secrets:/secrets:ro,Z" \
    "$OLD_IMAGE" run
```

Do not import the snapshot over a migrated volume: [Podman import merges files](https://docs.podman.io/en/latest/markdown/podman-volume-import.1.html), which can leave incompatible new files behind. The restored volume and secret directory become the active installation paths; use them in future replacement and backup commands. Keep the original state volume untouched until recovery is verified. Restoring the snapshot also restores its older users/session state; check any credentials rotated since that backup against native Lemonade before bringing access back into use.

## Compatibility limits

The initial release is a Lemonade-only gateway. It does not install Lemonade, models, GPU runtimes or host packages. Browser/API behaviour depends on the supported Lemonade and AuthCrunch versions; unknown machine routes are denied rather than automatically exposed.

Integration tests use controlled upstreams to verify routing, authentication boundaries and streams. Actual GitLab federation, model/backend installation, hardware-backed inference and each harness's complete deployment must be checked on the first real server. Screenshot placeholders are intentionally left for that deployment.
