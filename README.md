# LemonGate

**Secure LAN access for native [Lemonade Server](https://github.com/lemonade-sdk/lemonade).**

Keep Lemonade on the server's loopback interface. Use one browser login to manage it, and its existing API key from your laptop harness. LemonGate adds HTTPS, a local certificate authority and a **Connect a harness** page without putting an admin key in your browser.

## Install Lemonade first

Follow [Lemonade’s Linux installation guide](https://lemonade-server.ai/docs/guide/install/linux/) and install the server as a **native service** using your distribution’s package. Native Lemonade can access the host’s GPU drivers, downloaded runtimes and Podman backends directly; running Lemonade inside Docker adds device and nested-container setup. LemonGate itself can still run in Podman.

Prefer a native package over the strictly confined server Snap when you want host backend management. See [Linux setup](docs/linux-server.md) for distro differences, Snap limitations and service configuration.

## Configure Lemonade

Before starting LemonGate, follow [the native service setup](docs/linux-server.md#configure-the-native-system-service) and [Lemonade’s configuration reference](https://lemonade-server.ai/docs/guide/configuration/):

- Keep Lemonade on `127.0.0.1:13305` and allow your exact HTTPS proxy origin.
- Set **both** `LEMONADE_API_KEY` (for harnesses) and a **different** `LEMONADE_ADMIN_API_KEY` (for LemonGate) in the native service’s environment, then restart it.
- Confirm an unauthenticated `/v1/models` request returns **401** before continuing.

The API keys are environment variables, not `config.json` properties. Typing an admin key into LemonGate’s setup does **not** configure Lemonade: the same admin key must already be set on the native service. The browser password is a third, separate secret.

## Run with Podman

Linux is the initial deployment target. The container release targets amd64; downloadable bundles also include Linux arm64. Choose a stable hostname that your laptop resolves to the server, such as `lemonade.home.arpa`.

Create two private files without putting secrets in command history (use at least 16 characters for each secret):

```bash
mkdir -p secrets
chmod 700 secrets
read -rs -p 'Lemonade admin key: ' value; printf '%s' "$value" > secrets/lemonade-admin-key; unset value; echo
read -rs -p 'Browser login password: ' value; printf '%s' "$value" > secrets/portal-password; unset value; echo
chmod 600 secrets/*
podman volume create lemongate-state
```

Replace `lemonade.home.arpa` below with your chosen hostname and use the same origin in Lemonade’s configuration. Initialise once, then start:

```bash
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:v0.1.0
podman run --rm --network host \
  -v lemongate-state:/state \
  -v "$PWD/secrets:/secrets:ro,Z" \
  "$IMAGE" init --origin https://lemonade.home.arpa:8443 \
  --admin-key-file /secrets/lemonade-admin-key \
  --password-file /secrets/portal-password

podman run -d --name lemongate --restart unless-stopped --network host \
  -v lemongate-state:/state \
  -v "$PWD/secrets:/secrets:ro,Z" \
  "$IMAGE" run
```

Check the container using the same user and runtime that started it:

```bash
podman ps -a
podman logs --tail 100 lemongate
```

`docker logs` cannot inspect a rootless Podman container. See [installation checks and troubleshooting](docs/linux-server.md#check-the-lemongate-container) if startup or login fails.

Use rootless Podman for these commands: container UID 0 maps to your unprivileged host account. Rootless Docker uses the same commands with `docker` in place of `podman`; omit `,Z` on hosts without SELinux. For rootful Docker, see the [non-root recipe](docs/usage.md#rootful-docker). Host networking is for native Linux. It does not require privileged mode or the container runtime socket.

## Upgrade with Podman

Upgrades are manual: choose a published tag from [Releases](https://github.com/0x04-GuiltySpark/lemongate/releases), read its upgrade notes, and [back up state and secrets](docs/usage.md#back-up-and-upgrade) first. Allow a short interruption. Run from the same directory as the original installation, as the same user, and replace `REPLACE_WITH_RELEASE_TAG` below with the chosen tag (for example `v0.1.0` is the initial release):

```bash
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:REPLACE_WITH_RELEASE_TAG
podman pull "$IMAGE" &&
  podman stop lemongate &&
  podman rm lemongate &&
  podman run -d --name lemongate --restart unless-stopped --network host \
    -v lemongate-state:/state \
    -v "$PWD/secrets:/secrets:ro,Z" \
    "$IMAGE" run
podman logs --tail 100 lemongate
```

Keep the existing `lemongate-state` volume, secret files and mount paths; **do not run `init` again**. They preserve configuration, users and the CA. Check browser login and a harness request after upgrading. Keep the previous image and backup until these pass; see [rollback](docs/usage.md#rollback) if they fail.

## Trust the certificate

Caddy creates the CA and renews server certificates automatically. Export the **public** root on the server:

```bash
podman exec lemongate /usr/local/bin/lemongate export-ca > lemongate-root.crt
```

Copy that file to your laptop over an already trusted connection, for example SSH, and follow [the trust guide](docs/trust.md). Trust only the public certificate, never copy the CA's private keys. Keep TLS verification enabled.

Open `https://lemonade.home.arpa:8443`, log in as `admin` with your chosen browser password, and use **Connect a harness** for the base URL, fingerprint and setup instructions.

## Connect a harness

Set the harness's OpenAI-compatible base URL to:

```text
https://lemonade.home.arpa:8443/v1
```

Use your **regular Lemonade API key**, not the admin key or browser password. For a runtime using an explicit CA file:

```bash
export NODE_EXTRA_CA_CERTS="$HOME/.config/lemongate/root.crt"
# Python/HTTPX-based clients may use SSL_CERT_FILE instead.
```

The harness key permits inference and discovery through LemonGate, including normal automatic model loading. Explicit model management, configuration, monitoring and MCP require browser administration. Lemonade validates the original key; LemonGate does not issue another key.

See [security boundaries](docs/security.md) and [usage and recovery](docs/usage.md) for binary bundles, OAuth, rotation and limitations. [Releases](https://github.com/0x04-GuiltySpark/lemongate/releases) contain checksummed bundles; the release tag also identifies the container image.

## Screenshots

Screenshots will be added after the first real-server deployment: [login](docs/screenshots/README.md), Lemonade administration and Connect a harness.

## Development

```bash
go test -race ./...
go vet ./...
scripts/release-build.sh v0.1.0
```

LemonGate's Go components use the standard library. Release packaging includes a pinned AuthCrunch build; its licence is shipped separately. The project is early-stage: check the release notes for what was exercised against a real Lemonade installation. No model weights are bundled.

LemonGate code is MIT licensed. Caddy/AuthCrunch and their dependencies retain their own licences.
