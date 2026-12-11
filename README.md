# LemonGate

**Secure LAN access to native [Lemonade Server](https://github.com/lemonade-sdk/lemonade).**

Manage Lemonade through a browser login and connect harnesses using Lemonade’s own API keys. LemonGate adds HTTPS, a local CA and a **Connect a harness** page.

- Hostname and direct IP access, with configurable ports.
- One container; Lemonade stays on loopback.
- Automatic certificate renewal and reusable client trust.

## Run with Podman

Follow [the installation guide](docs/install.md), in order:

1. Configure native Lemonade and its two API keys.
2. Run interactive setup to enter credentials and review addresses.
3. Allow the generated addresses, then start the container.
4. Trust the CA and connect your browser or harness.

Linux amd64 is supported by the container; [binary bundles](docs/usage.md#linux-binary-bundle) also include arm64. [Releases](https://github.com/0x04-GuiltySpark/lemongate/releases) contain checksummed downloads.

## Upgrade with Podman

Follow [upgrade and recovery](docs/upgrades.md) for backup, container replacement and rollback. **Keep your state volume.** Interactive setup can update a stopped installation without resetting it.

## Guides

| Task | Guide |
| --- | --- |
| Install/configure native Lemonade, including systemd keys | [Linux server setup](docs/linux-server.md) |
| Start LemonGate with copyable commands | [Podman installation](docs/install.md) |
| Use `.local`, `.home.arpa`, IP addresses and LAN firewall rules | [LAN names and Avahi](docs/networking.md) |
| Trust the CA and connect a harness | [Client setup](docs/trust.md) |
| Initialise from mounted files without a terminal | [Automation](docs/automation.md) |
| Change addresses/ports, use Docker/binaries or enable OIDC | [Advanced configuration](docs/usage.md) |
| Diagnose startup, login or connection problems | [Troubleshooting](docs/troubleshooting.md) |
| Understand API permissions and session limits | [Security model](docs/security.md) |

[Screen captures](docs/screenshots/README.md) will follow the first real-server deployment. Real Lemonade/GPU and harness qualification is still in progress; see the release notes for tested scope.

## Development

```bash
go test -race ./...
go vet ./...
scripts/release-build.sh v0.3.3
```

LemonGate’s Go components use the standard library. Releases include pinned AuthCrunch and third-party licences; no model weights are bundled. LemonGate is MIT licensed.
