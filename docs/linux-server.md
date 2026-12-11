# Set up Lemonade on a Linux server

Install and secure native Lemonade first, then [install LemonGate](install.md). Run the system-service commands below on your Lemonade server with administrative access. Run LemonGate’s rootless Podman commands as your normal user.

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

Prefer native Lemonade for direct access to host GPU drivers, downloaded runtimes and Podman backends. LemonGate can stay in its rootless container.

Install host packages as the administrator when a backend requests them; the UI does not gain privileged `apt`/`dnf` access. See [container backend setup](https://lemonade-server.ai/docs/guide/configuration/container-backends/) for Podman, `crun`, GPU and service-account requirements.

### Is Snap equivalent?

Prefer native packages for host backend management:

- The [server Snap](https://github.com/lemonade-sdk/lemonade-server-snap/blob/main/snap/snapcraft.yaml) is strictly confined. Its manifest declares GPU/network interfaces, but no host Docker socket interface or bundled Podman runtime.
- [Confinement](https://snapcraft.io/docs/explanation/security/snap-confinement/) limits host access; do not assume the UI can manage host containers/packages. Downloaded backends depend on its interfaces and GPU support.
- Server Snap `lemonade-server` and desktop Snap `lemonade` are separate packages. A working desktop app does not qualify every backend.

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
| `LEMONADE_ADMIN_API_KEY` | Native service environment and LemonGate’s interactive setup prompt, with exactly the same value. |
| LemonGate browser password | Choose a new password for LemonGate’s browser user `admin` during interactive setup. It is unrelated to `LEMONADE_API_KEY`, `LEMONADE_ADMIN_API_KEY` and your Linux account password. |

Setting only the admin key leaves Lemonade’s regular API unauthenticated. Omitting the admin key makes it fall back to the regular key, removing the privilege separation. Both must be set to different values. These are environment variables, not JSON settings.

### 3. Keep the listener local and allow the proxy origin

Stop the service before manually editing its active `config.json`, so a running daemon cannot overwrite your changes:

```bash
sudo systemctl stop lemond
# Use the directory identified in step 1; this is the current Debian/RPM path.
sudoedit /var/lib/lemonade/config.json
```

Merge settings into the existing JSON object, preserving other fields and file ownership. Keep `host` as `127.0.0.1` and `port` as 13305. **`allowed_origins` is one comma-separated string, not a JSON array.** Include every exact HTTPS address printed by LemonGate, including hostname, `.local`, `.home.arpa` and IP when configured.

Setup prints a ready-to-copy `Lemonade allowed_origins:` value. For an existing container, read the complete saved list with:

```bash
podman exec lemongate /usr/local/bin/lemongate origins
```

If the container is stopped, use the same image version as your installation:

```bash
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:v0.3.2
podman run --rm -v lemongate-state:/state "$IMAGE" origins
```

Paste that output as the quoted `allowed_origins` value. This example generates the usual hostname aliases and optional default-interface IP before initial LemonGate setup; afterwards, use the saved list above as the authority:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
DEFAULT_IFACE=$(ip -4 route show default | awk '{print $5; exit}')
SERVER_IP=
if [ -n "$DEFAULT_IFACE" ]; then
  SERVER_IP=$(ip -4 addr show dev "$DEFAULT_IFACE" | awk '/inet / {sub(/\/.*/, "", $2); print $2; exit}')
fi
ALLOWED_ORIGINS="https://${SERVER_NAME}:${HTTPS_PORT},https://${SERVER_NAME}.local:${HTTPS_PORT},https://${SERVER_NAME}.home.arpa:${HTTPS_PORT}"
if [ -n "$SERVER_IP" ]; then
  ALLOWED_ORIGINS="${ALLOWED_ORIGINS},https://${SERVER_IP}:${HTTPS_PORT}"
fi
printf '{\n  "host": "127.0.0.1",\n  "port": 13305,\n  "allowed_origins": "%s",\n  "broadcast": false\n}\n' "$ALLOWED_ORIGINS"
```

Use the same `HTTPS_PORT` as LemonGate. On multihomed hosts, compare this example with the actual init output; include custom aliases too. Avoid `*`. Lemonade v2026.50.10 [documents this string format](https://github.com/lemonade-sdk/lemonade/blob/v2026.50.10/docs/guide/configuration/README.md#allowed-origins). Its older `LEMONADE_ALLOWED_ORIGINS` environment variable is deprecated and can override the file at startup: remove that variable from the service environment/drop-ins when using JSON. Keep both API key variables configured.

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

Run only one Lemonade service on port 13305.

For the server Snap:

1. Set distinct `lemonade-api-key` and `lemonade-admin-api-key` values with `sudo snap set lemonade-server <setting>=<value>` ([wrapper reference](https://github.com/lemonade-sdk/lemonade-server-snap/blob/main/scripts/env-wrapper)). Enter secrets privately; literal commands can remain in shell history.
2. Run `sudo snap restart lemonade-server.daemon` and repeat the authentication checks.
3. Confirm the daemon’s JSON path before editing; the interactive CLI can use different XDG paths.

Prefer native packages for host backend management.

## Next

Continue with [LemonGate installation](install.md). For optional `.local` discovery, see [LAN names and Avahi](networking.md).
