# Set up Lemonade on a Linux server

Install and secure native Lemonade first, then [start LemonGate](../README.md#run-with-podman). Run the system-service commands below on your Lemonade server with administrative access. Run LemonGate’s rootless Podman commands as your normal user.

## Choose the native package

Use [upstream’s Linux guide](https://lemonade-server.ai/docs/guide/install/linux/) and its instructions for your distribution. Download packages only from the linked upstream release or package repository and check the selected release’s requirements.

| Distribution | Native installation | Important difference |
| --- | --- | --- |
| [Ubuntu](https://lemonade-server.ai/docs/guide/install/ubuntu/) | Run `sudo add-apt-repository ppa:lemonade-team/stable`, then `sudo apt update`, then `sudo apt install lemonade-server`. | Upstream documents Ubuntu 24.04 LTS. Choose the PPA rather than the alternative Snap for this deployment. |
| [Debian](https://lemonade-server.ai/docs/guide/install/debian/) | Download the matching Debian `.deb`, then `sudo apt install ./<downloaded-package>.deb`. | The Debian 13 package needs `libcpp-httplib0.41` from `trixie-backports`; follow upstream’s backports setup first. Do not substitute the Ubuntu PPA. |
| [Fedora](https://lemonade-server.ai/docs/guide/install/fedora/) | Download the matching Fedora RPM, then `sudo dnf install ./<downloaded-package>.rpm`. | Upstream currently lists Fedora 43 and 44. Installing an fc44 RPM on Fedora 45 is a compatibility experiment, even if the daemon starts successfully. |
| [Arch](https://lemonade-server.ai/docs/guide/install/arch/) | `sudo pacman -S lemonade-server` | The package provides both system and user units. Choose one; upstream says the service is not started automatically. |

For the system-service deployment in this guide:

```bash
sudo systemctl enable --now lemond
systemctl --no-pager status lemond
```

Native Lemonade can use host GPU drivers, downloaded inference runtimes and host Podman backends without nesting another container runtime inside its own container. Keep LemonGate in its separate rootless container. Native installation does not grant the Lemonade UI permission to run arbitrary privileged `apt` or `dnf` commands: follow the backend’s displayed setup instructions as the administrator when host packages are needed. See [container backend setup](https://lemonade-server.ai/docs/guide/configuration/container-backends/) for runtime, GPU and service-account requirements; a minimal server may still need Podman and `crun` installed.

### Is Snap equivalent?

The [server Snap manifest](https://github.com/lemonade-sdk/lemonade-server-snap/blob/main/snap/snapcraft.yaml) uses **strict confinement**, with GPU/network interfaces but no declared host Docker socket interface or bundled Podman runtime. [Snap confinement](https://snapcraft.io/docs/explanation/security/snap-confinement/) restricts access to host resources. Consequently, do not assume the UI can manage host Podman containers or install host packages from this Snap. It is a different boundary from Docker, but also introduces constraints for host backend management; use the native package for this deployment. Individual downloaded backends may work in Snap, subject to its interfaces and GPU support.

The server Snap (`lemonade-server`) and desktop app Snap (`lemonade`) are separate packages. A working desktop app does not establish that its server has the host access needed for every backend.

## Configure the native system service

### 1. Find the configuration actually in use

Inspect the installed unit and startup log before editing files:

```bash
systemctl show lemond -p FragmentPath -p User -p StateDirectory
sudo journalctl -u lemond -b --no-pager | grep -F 'Config dir:'
```

Current upstream Debian/Ubuntu and Fedora packages use `/var/lib/lemonade/config.json` and run as `lemonade`. Older installations may use `/opt/var/lib/lemonade`; an executable at `/opt/bin/lemond` does not establish the configuration path. Use the logged directory, and inspect `systemctl cat lemond` locally if the log does not identify it. Avoid sharing environment files or unredacted unit output containing secrets. See [upstream configuration](https://lemonade-server.ai/docs/guide/configuration/).

### 2. Set both service keys

Choose two different, strong secrets, for example two separately generated values from `openssl rand -hex 32`. Create a root-readable environment file; the command below preserves an existing file:

```bash
sudo test -e /etc/lemond.keys.env || sudo install -m 600 /dev/null /etc/lemond.keys.env
sudo chmod 600 /etc/lemond.keys.env
sudoedit /etc/lemond.keys.env
```

Enter your actual values in the editor, replacing these placeholders:

```ini
LEMONADE_API_KEY=REPLACE_WITH_YOUR_REGULAR_KEY
LEMONADE_ADMIN_API_KEY=REPLACE_WITH_A_DIFFERENT_ADMIN_KEY
```

Add this drop-in with `sudo systemctl edit lemond`:

```ini
[Service]
EnvironmentFile=/etc/lemond.keys.env
```

This makes systemd pass the keys to the daemon. Exporting them in your login shell does not configure an already running system service. Upstream’s [packaged system unit](https://github.com/lemonade-sdk/lemonade/blob/v2026.50.10/data/lemond.service.in) also accepts `/etc/default/lemond`; the explicit drop-in above gives this guide one private file to maintain across native system packages. Keep any existing drop-in settings and avoid defining conflicting keys elsewhere.

| Secret | Where it belongs |
| --- | --- |
| `LEMONADE_API_KEY` | Native service environment and your laptop harness. |
| `LEMONADE_ADMIN_API_KEY` | Native service environment and LemonGate’s `secrets/lemonade-admin-key`, with exactly the same value. |
| LemonGate browser password | Choose a new password for LemonGate’s browser user `admin` and store it in `secrets/portal-password`. It is unrelated to `LEMONADE_API_KEY`, `LEMONADE_ADMIN_API_KEY` and your Linux account password. |

Setting only the admin key leaves Lemonade’s regular API unauthenticated. Omitting the admin key makes it fall back to the regular key, removing the privilege separation. Both must be set to different values. These are environment variables, not JSON settings.

### 3. Keep the listener local and allow the proxy origin

Stop the service before manually editing its active `config.json`, so a running daemon cannot overwrite your changes:

```bash
sudo systemctl stop lemond
# Use the directory identified in step 1; this is the current Debian/RPM path.
sudoedit /var/lib/lemonade/config.json
```

Merge settings into the existing JSON object, preserving other fields and file ownership. Keep `host` as `127.0.0.1`, `port` as 13305, and use the exact HTTPS addresses printed by LemonGate’s init for `allowed_origins`. This host-side example prints a matching JSON fragment using the hostname and optional default-interface IPv4; use the same `HTTPS_PORT` as LemonGate:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
DEFAULT_IFACE=$(ip -4 route show default | awk '{print $5; exit}')
SERVER_IP=
if [ -n "$DEFAULT_IFACE" ]; then
  SERVER_IP=$(ip -4 addr show dev "$DEFAULT_IFACE" | awk '/inet / {sub(/\/.*/, "", $2); print $2; exit}')
fi
printf '{\n  "host": "127.0.0.1",\n  "port": 13305,\n  "allowed_origins": ["https://%s:%s"' "$SERVER_NAME" "$HTTPS_PORT"
printf ', "https://%s.local:%s", "https://%s.home.arpa:%s"' "$SERVER_NAME" "$HTTPS_PORT" "$SERVER_NAME" "$HTTPS_PORT"
if [ -n "$SERVER_IP" ]; then
  printf ', "https://%s:%s"' "$SERVER_IP" "$HTTPS_PORT"
fi
printf '],\n  "broadcast": false\n}\n'
```

Copy the generated values into the active file. On hosts with multiple default routes, LemonGate selects the active route with the lowest metric; use the init output as the authority if that differs from this shell example. With no default IPv4, omit the IP origin. Custom DNS names or extra aliases must also appear in this list.

Disabling discovery broadcasts is optional. Keep the listener local; do not solve a connection problem by binding Lemonade to `0.0.0.0`. Runtime arguments in your installed unit can override JSON, so check them if these settings do not take effect.

```bash
sudo systemctl daemon-reload
sudo systemctl restart lemond
systemctl --no-pager status lemond
sudo ss -ltnp
```

Check that Lemonade and its backend/control ports listen only on loopback. Some versions report a separate WebSocket port such as 9000: verify its actual bind address, especially if the log reports a bind warning. LemonGate proxies WebSocket upgrades on the main upstream HTTP connection; do not open port 9000 to the LAN. Permit only LemonGate’s HTTPS port (8443 in these examples) through the server firewall for the intended LAN clients.

### 4. Verify authentication before starting LemonGate

After restarting, inspect `sudo systemctl --no-pager status lemond` and wait for `HTTP server listening` in the startup log. `active (running)` can appear before the socket is ready. An immediate connection refusal with curl status `000` is not an authentication failure: wait a few seconds and retry. If it persists, inspect `sudo journalctl -u lemond -n 50 --no-pager`.

Once the listener is ready, these requests should both print `401`:

```bash
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:13305/v1/models
curl -sS -o /dev/null -w '%{http_code}\n' \
  -H 'Authorization: Bearer deliberately-invalid-key' \
  http://127.0.0.1:13305/v1/models
```

Then check the real regular key without putting it into shell history or curl’s command-line arguments. These interactive commands use Bash:

```bash
read -rs -p 'Regular Lemonade key: ' key; echo
printf 'header = "Authorization: Bearer %s"\n' "$key" |
  curl --config - --fail-with-body http://127.0.0.1:13305/v1/models
unset key
```

Expect a successful JSON response; an empty model list is fine. If either unauthenticated request succeeds, fix the native service environment before continuing. Loading `/` without a key only tests that the public HTML shell is available.

## Other installation modes

Do not apply system-service paths blindly to these installations:

| Installation | Configuration and key setup |
| --- | --- |
| Native system unit, including Arch | Inspect the installed `lemond.service` and startup log. The explicit environment-file drop-in above works with a system unit; confirm the active JSON directory instead of assuming every distro shares the Debian/RPM path. |
| Native user unit | Use `systemctl --user` and `journalctl --user`, without `sudo`. Upstream’s [user unit](https://github.com/lemonade-sdk/lemonade/blob/main/data/lemond-user.service.in) reads `%E/lemonade/lemond.conf` (`~/.config/lemonade/lemond.conf` by default) for environment variables. Inspect your packaged unit; a user drop-in can point to a private environment file in your home instead. |
| Standalone `lemond` | Set the keys in the environment of the process you launch. The usual JSON location is `~/.config/lemonade/config.json`, unless explicit configuration-directory arguments change it. Running the CLI as root can select root’s configuration rather than your daemon’s. |
| Server Snap | Use the Snap configuration keys below. Its daemon runs as `lemonade-server.daemon`, with persistent state under `/var/snap/lemonade-server/common`; inspect `sudo snap logs lemonade-server.daemon` for the active configuration directory. Native `/etc/default/lemond` settings do not configure this service. |

Run only one Lemonade service on port 13305. For Snap specifically, the [environment wrapper](https://github.com/lemonade-sdk/lemonade-server-snap/blob/main/scripts/env-wrapper) accepts `lemonade-api-key` and `lemonade-admin-api-key` via `sudo snap set lemonade-server <setting>=<value>`. Set **both** to distinct values, then run `sudo snap restart lemonade-server.daemon` and repeat the authentication checks. Enter actual values privately; literal commands containing keys can be retained in shell history. The Snap daemon and interactive CLI can use different XDG paths, so confirm which JSON file the daemon reads before editing it. Prefer native packages for the host management workflow described above.

## Check the LemonGate container

Return to the [Podman instructions](../README.md#run-with-podman), entering the exact native `LEMONADE_ADMIN_API_KEY` value into `secrets/lemonade-admin-key`. Choose a new, separate password for LemonGate’s `admin` browser login when creating `secrets/portal-password`. An arbitrary new admin API key will not authenticate against Lemonade.

Run these as the same normal user who created the container:

```bash
podman ps -a
podman logs --tail 100 lemongate
```

A rootless Podman container belongs to that user’s Podman engine. `docker logs` uses a separate engine and may fail on Docker socket permissions; use `podman logs` for this container. Changing Docker group membership or using `sudo docker` does not fix that mismatch. Likewise, native Lemonade’s backend containers run as its service account and may not appear in your normal user’s `podman ps`.

Before opening the browser, make sure the chosen hostname resolves to the server on your laptop. Export and trust the CA using the [trust guide](trust.md). If browser administration fails but the container is running, check that the two admin-key copies match and that Lemonade allows the exact browser origin, including `https://` and the selected port. Read logs locally and redact secrets before sharing them. If the container has exited, inspect those logs before reinitialising or deleting state.

A complete check needs browser login, an authenticated model-list request through LemonGate and a real harness request, plus rejection of missing/wrong keys through the proxy. Starting the daemon and container alone does not verify GPU backends, browser administration or inference on a new distro.

### Browser cannot reach the portal

Open one of the exact HTTPS addresses printed during `init`. Version 0.2.0 can serve its configured hostname and IP simultaneously, with certificates for each. An unconfigured hostname/IP is rejected; plain HTTP on the HTTPS port is unsupported. For name access, configure LAN DNS or a laptop hosts-file entry; IP access does not need DNS. The short name obtained with `hostname -s` on the server must resolve on the laptop too.

The startup messages `server running` and `certificate obtained successfully` confirm the listener and local certificate were created. `root certificate trust store installation disabled` is expected: a container cannot enrol the CA into your laptop’s trust store. Follow the [CA export and trust instructions](../README.md#trust-the-certificate). The disabled admin endpoint and HTTP redirects are intentional; the Caddy formatting warning alone does not prevent startup.

On the server, test the configured hostname while forcing a loopback connection, without disabling certificate verification:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
podman exec lemongate /usr/local/bin/lemongate export-ca > lemongate-root.crt
curl --cacert ./lemongate-root.crt \
  --resolve "${SERVER_NAME}:${HTTPS_PORT}:127.0.0.1" \
  -I "https://${SERVER_NAME}:${HTTPS_PORT}/"
```

An unauthenticated root request should redirect to login. If the local test works but the laptop connection times out, check routing and the server’s active firewall zone. On Fedora, inspect `sudo firewall-cmd --get-active-zones` and permit the selected TCP port (8443 by default) in the zone covering the intended LAN, according to your access policy. Do not expose native Lemonade or backend ports. If the laptop reaches the site but reports an unknown issuer, enrol the exported public CA; a name mismatch means the URL and configured origin differ. Test from the laptop after fixing name resolution and trust. If it still fails, preserve the exact browser/curl error to distinguish DNS, timeout, TLS and application failures.

## Avahi and local name resolution

Avahi advertises the native server’s hostname in the `.local` mDNS domain. It normally makes `hostname.local` available on the same LAN, subject to client support, multicast delivery and firewall rules. It does not create a bare-name DNS record, a `.home.arpa` zone or arbitrary aliases such as `lemonade.hostname.local`. See the [Avahi configuration reference](https://github.com/avahi/avahi/blob/master/man/avahi-daemon.conf.5.xml.in) and [the home.arpa specification](https://www.rfc-editor.org/rfc/rfc8375). DNS resolution and LemonGate’s HTTPS certificate/site configuration are separate steps.

Install Avahi using the [README commands](../README.md#optional-home-discovery-with-avahi). For a server installed from Snap or a standalone Lemonade binary, choose the package command for the underlying Linux distribution; do not install Avahi inside LemonGate’s container. Check the published name locally with `systemctl --no-pager status avahi-daemon`; if a name collision changes it, use the actual name and configure the matching LemonGate alias.

### Firewall and laptop checks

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

On Linux this tests the resolver applications normally use. `nslookup` usually queries unicast DNS and is not a portable mDNS test; a systemd-resolved stub can make it work on some installations. If resolution fails on a Linux laptop, check its resolver setup: Debian/Ubuntu offer `libnss-mdns`, Fedora and Arch offer `nss-mdns`; [Arch’s Avahi guide](https://wiki.archlinux.org/title/Avahi) explains NSS configuration and interactions with systemd-resolved. Use your distro’s supported mDNS path and preserve existing resolver settings. The client’s Avahi/resolved services and firewall also need to permit mDNS. macOS normally supplies Bonjour; other platforms and applications depend on their mDNS support.

### Advertise only the LAN interface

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

### Add the names to an existing LemonGate installation

The README’s fresh-init example includes the `.local` and `.home.arpa` aliases. Existing v0.2.0 installations can add them without reinitialising users or the CA. Use the same selected port, state volume and upgraded image, and run from the installation directory. The example rebuilds the alias list from the short name plus the optional default-interface IPv4; append any other existing custom aliases before applying it:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:v0.2.0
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
podman stop lemongate &&
  podman run --rm --network host -v lemongate-state:/state \
    "$IMAGE" configure "${ORIGIN_ARGS[@]}"
```

Copy the printed URLs to native Lemonade’s `allowed_origins`, restart its service, then run `podman start lemongate`. Add a LAN DNS/hosts record for `.home.arpa` only if you want that URL; it will not resolve through Avahi alone. The public CA remains the same, and LemonGate issues certificates for the added names. Plain `configure --auto` replaces this list with the discovered short hostname/IP, so retain these explicit aliases when refreshing it.
