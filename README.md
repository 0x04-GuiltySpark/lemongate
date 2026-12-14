# LemonGate

**Secure LAN access to native [Lemonade Server](https://github.com/lemonade-sdk/lemonade).**

Manage Lemonade through a browser login and connect harnesses using Lemonade’s own API keys. LemonGate adds HTTPS, a local CA and a **Connect a harness** page.

- Hostname and direct IP access, with configurable ports.
- One container; Lemonade stays on loopback.
- Automatic certificate renewal and reusable client trust.
- A built-in [API Console](docs/usage.md#api-console) with a live endpoint reference, model aliases and speech playback without curl.

## Quick start or upgrade

Install [native Lemonade](https://lemonade-server.ai/docs/guide/install/linux/) using your distro package, **not Snap**. Then run with sudo access:

```bash
curl -fsSL --proto '=https' --tlsv1.2 \
  https://raw.githubusercontent.com/0x04-GuiltySpark/lemongate/main/install.sh | sudo bash
```

The [installer](install.sh) requires sudo/root, creates a dedicated `lemongate` account, prefers rootless Podman and falls back to a verified binary bundle with a user systemd service. It configures native Lemonade and startup after reboot, and offers optional Prometheus forwarding. **Rerun the same command to upgrade or reinstall the latest release**, keeping the detected method, credentials and CA.

Requires native Linux with systemd and sudo/root access. Gateway services run as `lemongate`, independently of your login. Existing `lemongate` Podman containers and installer-managed binary services are detected; custom service units use the manual guides below. Allow the HTTPS port through your LAN firewall and [trust the CA](docs/trust.md) on your laptop.

To change passwords or addresses, use [reconfiguration](docs/install.md#reconfigure); rerunning the installer keeps those settings.

## API Console

Open the green leaf menu → **API Console** to use native API features not yet exposed in Lemonade’s Web UI, including model aliases. Send requests, inspect JSON/audio responses and browse endpoint descriptions, parameters, examples and schemas alongside the editor. [Console guide](docs/usage.md#api-console).

## Screenshots

**Sign in with your browser password.**

![LemonGate password-only login](docs/screenshots/login.png)

**Manage Lemonade, with sign-out in the corner leaf menu.**

![Lemonade chat interface with the LemonGate leaf logout menu open](docs/screenshots/logout-menu.png)

## Manual installation with Podman

Follow [the installation guide](docs/install.md), in order:

1. [Create the service account](docs/service-account.md), then choose two API keys and a separate browser password.
2. Initialise and start LemonGate.
3. Install native Lemonade with those keys and the generated origin settings.
4. Trust the CA and connect your browser or harness.

Linux amd64 is supported by the container; [binary bundles](docs/usage.md#linux-binary-bundle) also include arm64. [Releases](https://github.com/0x04-GuiltySpark/lemongate/releases) contain checksummed downloads.

## Manual upgrade with Podman

Follow [upgrade and recovery](docs/upgrades.md) for backup, container replacement and rollback. **Keep your state volume.** Interactive setup can update a stopped installation without resetting it.

## Guides

| Task | Guide |
| --- | --- |
| Create the dedicated account and run service commands | [Service account](docs/service-account.md) |
| Install/configure native Lemonade, including systemd keys | [Linux server setup](docs/linux-server.md) |
| Start LemonGate with copyable commands | [Podman installation](docs/install.md) |
| Use `.local`, `.home.arpa`, IP addresses and LAN firewall rules | [LAN names and Avahi](docs/networking.md) |
| Trust the CA and connect a harness | [Client setup](docs/trust.md) |
| Initialise from mounted files without a terminal | [Automation](docs/automation.md) |
| Change addresses/ports, use Docker/binaries or enable OIDC | [Advanced configuration](docs/usage.md) |
| Diagnose startup, login or connection problems | [Troubleshooting](docs/troubleshooting.md) |
| Scrape native Prometheus metrics with vmagent | [Monitoring](docs/monitoring.md) |
| Understand API permissions and session limits | [Security model](docs/security.md) |

[See the login and logout menu](docs/screenshots/README.md) from a native Lemonade deployment. Real Lemonade/GPU and harness qualification is still in progress; see the release notes for tested scope.

## Development

```bash
go test -race ./...
go vet ./...
node scripts/test-console.mjs
scripts/release-build.sh "$(git describe --tags --abbrev=0)"
```

LemonGate’s Go components use the standard library. Releases include pinned AuthCrunch and its required [third-party licences and inventories](third_party/README.md); no model weights are bundled. LemonGate is MIT licensed.
