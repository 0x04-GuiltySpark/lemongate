# LAN names and Avahi

For server commands, first define `lg` from [service account setup](service-account.md#3-enable-startup-and-define-lg). It runs Podman and user services as `lemongate` using sudo. Existing personal-account installations must [migrate first](upgrades.md#move-an-existing-installation-to-the-service-account).

LemonGate can serve several names and an IP, each with a certificate. Name resolution is configured separately:

| Address | How clients find it |
| --- | --- |
| Server IP | No DNS needed. Use a stable address/DHCP reservation. |
| `hostname.local` | Avahi/mDNS on a multicast-capable LAN. |
| `hostname.home.arpa` | Your LAN DNS or a hosts entry. |
| Bare hostname | Your LAN DNS/search configuration or a hosts entry; Avahi alone does not guarantee it. |

All addresses still require CA trust and login/API keys. LemonGate does not install Avahi or publish DNS records.

## Install Avahi on the server

Run only the line for your distro:

```bash
sudo dnf install avahi && sudo systemctl enable --now avahi-daemon  # Fedora/RHEL
sudo apt install avahi-daemon && sudo systemctl enable --now avahi-daemon  # Debian/Ubuntu
sudo pacman -S avahi && sudo systemctl enable --now avahi-daemon  # Arch
```

Avahi publishes `hostname.local` on the same LAN. Check its actual name with `systemctl --no-pager status avahi-daemon`; collisions may change it. Configure a matching LemonGate alias if that happens.

Use the package command for the host’s distro, including when Lemonade itself was installed with Snap. Install Avahi on the host, not inside LemonGate. References: [Avahi configuration](https://github.com/avahi/avahi/blob/master/man/avahi-daemon.conf.5.xml.in), [home.arpa specification](https://www.rfc-editor.org/rfc/rfc8375).

## Firewall and laptop checks

On a server using firewalld, inspect the active zones and select the one attached to your intended LAN. This example prompts for it rather than modifying an assumed default zone:

```bash
HTTPS_PORT=8443
sudo firewall-cmd --get-active-zones
read -r -p 'Firewall zone for the LAN interface: ' LAN_ZONE
sudo firewall-cmd --permanent --zone="$LAN_ZONE" --add-service=mdns &&
  sudo firewall-cmd --permanent --zone="$LAN_ZONE" --add-port="${HTTPS_PORT}/tcp" &&
  sudo firewall-cmd --reload
```

For other firewalls, allow UDP 5353 multicast and the selected HTTPS TCP port on the intended LAN. Do not open native Lemonade/backend ports. Avahi does not bypass isolated guest Wi-Fi, VLAN boundaries or multicast filtering. Do not enable a multicast reflector as a routine workaround.

Test from the **laptop**, entering the server hostname obtained during setup, not the laptop’s own hostname:

```bash
read -r -p 'Server short hostname: ' SERVER_NAME
getent hosts "${SERVER_NAME}.local"
```

If laptop lookup fails:

- Check its mDNS resolver and firewall. Debian/Ubuntu offer `libnss-mdns`; Fedora/Arch offer `nss-mdns`. Follow [distro resolver guidance](https://wiki.archlinux.org/title/Avahi) and preserve existing settings.
- Use `getent` for Linux application resolution. `nslookup` normally tests unicast DNS; it only exercises mDNS on some resolver setups.
- macOS normally supplies Bonjour. Other platforms/applications depend on their mDNS support.

## Advertise only the LAN interface

If lookup returns container-bridge addresses such as those on `docker0`, restrict Avahi’s interfaces in `/etc/avahi/avahi-daemon.conf`. Find the LAN interface using the default route, verifying it is the desired interface on multihomed/VPN hosts:

```bash
LAN_IFACE=$(ip -4 route show default | awk '{print $5; exit}')
if [ -n "$LAN_IFACE" ]; then
  printf 'Add under [server] in avahi-daemon.conf: allow-interfaces=%s\n' "$LAN_IFACE"
fi
sudoedit /etc/avahi/avahi-daemon.conf
sudo systemctl restart avahi-daemon
```

Merge the printed `allow-interfaces=` setting into the existing `[server]` section. Do not replace the file or create a second section; preserve other settings. Retest from the laptop and check that returned addresses belong to the server’s reachable LAN interfaces. A successful lookup on the server alone is insufficient.

## Add names to an existing installation

The [fresh-install example](install.md#2-run-interactive-setup) includes the `.local` and `.home.arpa` aliases. Existing v0.2.0 or later installations can add them without reinitialising users or the CA. Use the same selected port, state volume and upgraded image, and run from the installation directory. The example rebuilds the alias list from the short name plus the optional default-interface IPv4; append any other existing custom aliases before applying it:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:v0.6.0
DEFAULT_IFACE=$(ip -4 route show default | awk '{print $5; exit}')
SERVER_IP=
if [ -n "$DEFAULT_IFACE" ]; then
  SERVER_IP=$(ip -4 addr show dev "$DEFAULT_IFACE" | awk '/inet / {sub(/\/.*/, "", $2); print $2; exit}')
fi
ORIGIN_ARGS=(--origin "https://${SERVER_NAME}:${HTTPS_PORT}"
  --alias "https://${SERVER_NAME}.local:${HTTPS_PORT}"
  --alias "https://${SERVER_NAME}.home.arpa:${HTTPS_PORT}")
if [ -n "$SERVER_IP" ]; then
  ORIGIN_ARGS+=(--alias "https://${SERVER_IP}:${HTTPS_PORT}")
fi
lg systemctl --user stop lemongate &&
  lg podman run --rm --network host -v lemongate-state:/state \
    "$IMAGE" configure "${ORIGIN_ARGS[@]}"
```

Copy the printed URLs to native Lemonade’s `allowed_origins`, restart its service, then run `lg systemctl --user start lemongate`. Add a LAN DNS/hosts record for `.home.arpa` only if you want that URL; it will not resolve through Avahi alone. The public CA remains the same, and LemonGate issues certificates for the added names. Plain `configure --auto` replaces this list with the discovered short hostname/IP, so retain these explicit aliases when refreshing it.
