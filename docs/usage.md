# Usage and recovery

## Linux binary bundle

Download the matching archive and `SHA256SUMS` from the same [release](https://github.com/0x04-GuiltySpark/lemongate/releases). Verify before extracting:

```bash
sha256sum --ignore-missing --check SHA256SUMS
tar -xzf lemongate_0.1.0_linux_amd64.tar.gz
cd lemongate_0.1.0_linux_amd64
```

Keep the three executables together. Create the private secret files as shown in the README, then initialise and run as an unprivileged account:

```bash
bin/lemongate init --state ./state \
  --origin https://lemonade.home.arpa:8443 \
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
mkdir -p state
chmod 700 state
docker run --rm --network host --user "$(id -u):$(id -g)" \
  -v "$PWD/state:/state" -v "$PWD/secrets:/secrets:ro" \
  ghcr.io/0x04-guiltyspark/lemongate:v0.1.0 init \
  --origin https://lemonade.home.arpa:8443 \
  --admin-key-file /secrets/lemonade-admin-key \
  --password-file /secrets/portal-password
docker run -d --name lemongate --restart unless-stopped --network host \
  --user "$(id -u):$(id -g)" \
  -v "$PWD/state:/state" -v "$PWD/secrets:/secrets:ro" \
  ghcr.io/0x04-guiltyspark/lemongate:v0.1.0 run
```

Add the appropriate SELinux label on Fedora. Keep state and secrets private; do not make them world-readable to solve ownership errors.

## OAuth and configuration

Local password login is the default. Register an OAuth application with this callback (substitute your public hostname):

```text
https://lemonade.home.arpa:8443/auth/oauth2/external/authorization-code-callback
```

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
podman load -i lemongate_0.1.0_linux_amd64_image.tar.gz
```

Then use the README's normal image name and commands. The archive contains the same versioned image, not a separate installation method.

## Keys and sessions

- Set both native Lemonade keys. The regular key protects inference; the distinct admin key stays on the server and supplies browser administration.
- Put only the regular key in the harness's secret/environment configuration. LemonGate forwards it for Lemonade to validate and never substitutes an administrator credential.
- A native regular key may have broader privileges inside Lemonade. LemonGate's method/path policy narrows remote machine access to inference/discovery; explicit management and MCP remain browser-only.
- Rotate the regular key in Lemonade and update harnesses. Do not assume Lemonade supplies independent per-device keys.
- Rotate the server-side admin key and restart the proxy using the new secret file. Follow the release's session-expiry/logout contract; access JWTs last at most five minutes; deleting browser cookies on logout does not revoke a copied token before its expiry. Established WebSockets are not retroactively revoked by cookie deletion; close them when ending an admin session.

## Back up and upgrade

Back up the private state volume and secret files using access-controlled storage. They contain identity/session material and CA private keys. Do not upload a backup to GitHub.

Upgrade by selecting a new explicit image tag while retaining state. Keep the previous image and backup for rollback. Normal certificate renewal retains trust; intentional CA replacement requires re-enrolling clients using the trust guide.

## Compatibility limits

The initial release is a Lemonade-only gateway. It does not install Lemonade, models, GPU runtimes or host packages. Browser/API behaviour depends on the supported Lemonade and AuthCrunch versions; unknown machine routes are denied rather than automatically exposed.

Integration tests use controlled upstreams to verify routing, authentication boundaries and streams. Actual GitLab federation, model/backend installation, hardware-backed inference and each harness's complete deployment must be checked on the first real server. Screenshot placeholders are intentionally left for that deployment.
