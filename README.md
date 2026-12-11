# LemonGate

**Secure LAN access for native [Lemonade Server](https://github.com/lemonade-sdk/lemonade).**

Keep Lemonade on the server's loopback interface. Use one browser login to manage it, and its existing API key from your laptop harness. LemonGate adds HTTPS, a local certificate authority and a **Connect a harness** page without putting an admin key in your browser.

## Install Lemonade first

Follow [Lemonade’s Linux installation guide](https://lemonade-server.ai/docs/guide/install/linux/) and install the server as a **native service** using your distribution’s package. Native Lemonade can access the host’s GPU drivers, downloaded runtimes and Podman backends directly; running Lemonade inside Docker adds device and nested-container setup. LemonGate itself can still run in Podman.

Prefer a native package over the strictly confined server Snap when you want host backend management. See [Linux setup](docs/linux-server.md) for distro differences, Snap limitations and service configuration.

## Configure Lemonade

For a native **system** service, use a systemd override to load a private environment file. Run these setup blocks in the same Bash terminal on the server. First create the file (preserving an existing one):

```bash
sudo test -e /etc/lemond.keys.env || sudo install -m 600 /dev/null /etc/lemond.keys.env
sudo chmod 600 /etc/lemond.keys.env
sudoedit /etc/lemond.keys.env
```

Put two different strong keys in that file, replacing the placeholders:

```ini
LEMONADE_API_KEY=YOUR_REGULAR_KEY
LEMONADE_ADMIN_API_KEY=YOUR_DIFFERENT_ADMIN_KEY
```

Run `sudo systemctl edit lemond` and add:

```ini
[Service]
EnvironmentFile=/etc/lemond.keys.env
```

Apply it, then inspect the service status:

```bash
sudo systemctl daemon-reload
sudo systemctl restart lemond
sudo systemctl --no-pager status lemond
```

Lemonade can take a few seconds to open its HTTP listener after restarting. Wait for the log message `HTTP server listening` before checking authentication; `active (running)` alone only confirms the process started. Then run this separately and expect **401**:

```bash
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:13305/v1/models
```

If curl reports connection refused and `000` immediately after the restart, the listener may still be starting. Wait a few seconds and retry. If it persists, inspect `sudo journalctl -u lemond -n 50 --no-pager`. `000` is a connection failure, not an authentication result.

Keep Lemonade on loopback and configure its `allowed_origins` to include the addresses selected below. See [the Linux setup guide](docs/linux-server.md#configure-the-native-system-service) for JSON paths, origin configuration and distro/user-service/Snap differences, and [upstream configuration](https://lemonade-server.ai/docs/guide/configuration/).

Give `LEMONADE_API_KEY` to harnesses. Copy the **exact value of `LEMONADE_ADMIN_API_KEY`** from the native service configuration into LemonGate’s admin-key file below; do not generate a new key at that prompt. Choose a separate password for LemonGate’s browser login as `admin`; it is unrelated to either Lemonade API key and is not your Linux account password. The two API keys are environment variables, not JSON properties.

## Optional: home discovery with Avahi

For home networks without router DNS records, install Avahi **on the server** to advertise `$(hostname -s).local` to mDNS-capable clients on the same LAN. Run only the line for your distribution:

```bash
sudo dnf install avahi && sudo systemctl enable --now avahi-daemon  # Fedora/RHEL
sudo apt install avahi-daemon && sudo systemctl enable --now avahi-daemon  # Debian/Ubuntu
sudo pacman -S avahi && sudo systemctl enable --now avahi-daemon  # Arch
```

For a server called `minerva`, use `https://minerva.local:8443` with the default port. The setup below configures certificates/sites for the short name, `.local`, `.home.arpa` and the detected IP. Avahi supplies **`.local` resolution only**: `.home.arpa` still needs LAN DNS or a hosts entry, and the bare hostname is not guaranteed to resolve. All addresses still require CA trust and login/API keys.

Allow mDNS (UDP 5353) on the server’s LAN firewall zone, in addition to LemonGate’s HTTPS port. Clients must support mDNS and share a multicast-capable LAN; guest Wi-Fi/VLAN isolation may prevent it. See [Avahi setup and troubleshooting](docs/linux-server.md#avahi-and-local-name-resolution) for firewall commands, Linux client resolution, and excluding Docker/VPN interfaces from advertisements. LemonGate serves these names; it does not install Avahi or publish DNS records itself.

## Run with Podman

Linux is the initial deployment target. The container release targets amd64; downloadable bundles also include Linux arm64. Version 0.2.0 can detect the server name and default-interface IPv4 address, serving both simultaneously. Choose the public HTTPS port:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
```

The example passes the host’s name to the init container; LemonGate reads the default IPv4 interface directly through host networking. If no suitable IPv4 address is available, setup uses the hostname URLs without an IP alias. For a server named `minerva`, the name URL is `https://minerva:8443`. Change `HTTPS_PORT` to another unprivileged port, such as 9443, before initialising. On multihomed/VPN hosts, check the detected IP and use [explicit origins](docs/usage.md#change-hostname-ip-or-port) if the default route selects the wrong network. Your laptop must resolve the server name through DNS or a hosts entry; IP access works independently. Use stable addresses or DHCP reservations.

Create two private files without putting secrets in command history (use at least 16 characters for each secret):

- `secrets/lemonade-admin-key`: enter the **same value as `LEMONADE_ADMIN_API_KEY`** in `/etc/lemond.keys.env` (or your native Lemonade service’s environment).
- `secrets/portal-password`: choose a **new, separate password** for LemonGate’s browser user `admin`. You choose this password; do not reuse `LEMONADE_API_KEY` or `LEMONADE_ADMIN_API_KEY`.

```bash
mkdir -p secrets
chmod 700 secrets
read -rs -p 'Existing LEMONADE_ADMIN_API_KEY value (same as native service): ' value; printf '%s' "$value" > secrets/lemonade-admin-key; unset value; echo
read -rs -p 'Choose a new LemonGate browser password for admin: ' value; printf '%s' "$value" > secrets/portal-password; unset value; echo
chmod 600 secrets/*
podman volume create lemongate-state
```

Initialise once. With no `--origin`, LemonGate discovers the addresses and uses `--port` for its HTTPS listeners:

```bash
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:v0.2.0
podman run --rm --network host --hostname "$SERVER_NAME" \
  -v lemongate-state:/state \
  -v "$PWD/secrets:/secrets:ro,Z" \
  "$IMAGE" init --port "$HTTPS_PORT" \
  --alias "https://${SERVER_NAME}.local:${HTTPS_PORT}" \
  --alias "https://${SERVER_NAME}.home.arpa:${HTTPS_PORT}" \
  --admin-key-file /secrets/lemonade-admin-key \
  --password-file /secrets/portal-password
```

Init prints every HTTPS address it saved, including the two name aliases above. Add those addresses to native Lemonade’s `allowed_origins` and restart native Lemonade ([configuration steps](docs/linux-server.md#3-keep-the-listener-local-and-allow-the-proxy-origin)). Then start LemonGate:

```bash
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

With host networking, `--port` controls discovered listeners; explicit `--origin`/`--alias` URLs can also select ports; `-p` mappings and the image’s `EXPOSE 8443` metadata do not change them. Permit your selected TCP port through the LAN firewall. HTTPS and CA trust apply to both addresses; browser sessions are separate for the hostname and IP. Aliases currently require the default internal-CA TLS mode.

Use rootless Podman for these commands: container UID 0 maps to your unprivileged host account. Rootless Docker uses the same commands with `docker` in place of `podman`; omit `,Z` on hosts without SELinux. For rootful Docker, see the [non-root recipe](docs/usage.md#rootful-docker). Host networking is for native Linux. It does not require privileged mode or the container runtime socket.

## Upgrade with Podman

Upgrades are manual: choose a published tag from [Releases](https://github.com/0x04-GuiltySpark/lemongate/releases), read its upgrade notes, and [back up state and secrets](docs/usage.md#back-up-and-upgrade) first. Allow a short interruption. Run from the same directory as the original installation, as the same user, and replace `REPLACE_WITH_RELEASE_TAG` below with the chosen tag (for example `v0.2.0`):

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

Changing an existing hostname, IP or port? Use [reconfiguration](docs/usage.md#change-hostname-ip-or-port) after upgrading; this preserves state and CA trust.

## Trust the certificate

Caddy creates the CA and renews server certificates automatically. Export the **public** root on the server:

```bash
podman exec lemongate /usr/local/bin/lemongate export-ca > lemongate-root.crt
```

Copy that file to your laptop over an already trusted connection, for example SSH, and follow [the trust guide](docs/trust.md). Trust only the public certificate, never copy the CA's private keys. Keep TLS verification enabled.

Open either URL printed during setup, log in as `admin` with your chosen browser password, and use **Connect a harness** for the base URL, fingerprint and setup instructions. A certificate is issued for each explicitly configured hostname/IP, using the same CA.

## Connect a harness

Set the harness's OpenAI-compatible base URL to:

```bash
printf 'Hostname API: https://%s:%s/v1\n' "$SERVER_NAME" "$HTTPS_PORT"
```

Alternatively append `/v1` to the IP URL printed at initialisation. The Connect page displays the API URL for whichever address you opened.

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
scripts/release-build.sh v0.2.0
```

LemonGate's Go components use the standard library. Release packaging includes a pinned AuthCrunch build; its licence is shipped separately. The project is early-stage: check the release notes for what was exercised against a real Lemonade installation. No model weights are bundled.

LemonGate code is MIT licensed. Caddy/AuthCrunch and their dependencies retain their own licences.
