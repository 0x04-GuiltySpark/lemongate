# Set up Lemonade on a Linux server

For server commands, first define `lg` from [service account setup](service-account.md#3-enable-startup-and-define-lg). It runs Podman and user services as `lemongate` using sudo. Existing personal-account installations must [migrate first](upgrades.md#move-an-existing-installation-to-the-service-account).

First [initialise and start LemonGate](install.md#1-choose-credentials), choosing your two API keys and browser password. Then follow this guide to install native Lemonade with those same keys. Run the system-service commands below on your Lemonade server with administrative access. Run LemonGate’s rootless Podman commands as your normal user.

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
systemctl show lemond -p FragmentPath -p User -p StateDirectory -p CacheDirectory
getent passwd lemonade | cut -d: -f1,6
sudo journalctl -u lemond -b --no-pager | grep -F 'Config dir:'
```

Current native Debian/Ubuntu and Fedora system services run as `lemonade`. **Configuration, backend downloads and the service account’s home are separate locations:**

| Purpose | Location |
| --- | --- |
| Persistent JSON configuration | `/var/lib/lemonade/config.json`, selected by the unit’s `StateDirectory=lemonade`. |
| Downloaded backend binaries/runtimes | `/var/cache/lemonade`, selected by `CacheDirectory=lemonade`. |
| Default Hugging Face model cache | `<service-account-home>/.cache/huggingface/hub`. |
| Default rootless Podman images/layers | `<service-account-home>/.local/share/containers`, unless container storage is configured elsewhere. |

The [v2026.50.10 RPM installer](https://github.com/lemonade-sdk/lemonade/blob/v2026.50.10/src/cpp/postinst-rpm) creates the account with home `/opt/var/lib/lemonade`. Models and container layers can therefore remain under `/opt` while **`/var/lib/lemonade/config.json` is still the active config**. The [Debian installer](https://github.com/lemonade-sdk/lemonade/blob/v2026.50.10/contrib/debian/lemonade-server.postinst) instead uses `/var/lib/lemonade` as home and migrates the legacy home; do not assume that migration also happens on Fedora.

Confirm the home with `getent` above and the config directory with the startup log. Explicit directory settings can override defaults. Do not move model caches or container storage just to match the config path. See [upstream configuration](https://lemonade-server.ai/docs/guide/configuration/). If the log does not identify the directory, inspect `systemctl cat lemond` locally; avoid sharing environment files or unredacted unit output containing secrets.

### 2. Set both service keys

Use the two API keys already chosen during LemonGate setup. Create a root-readable environment file; this preserves an existing file:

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

Configure **native Lemonade**, using the exact hostname/IP addresses saved by LemonGate. Keep the two API keys in `/etc/lemond.keys.env`; put the origin list in Lemonade’s `config.json`.

With LemonGate running from the previous setup steps, run this through the `lemongate` account helper to **print all three JSON settings to merge**:

```bash
LEMONADE_ORIGINS=$(lg podman exec lemongate /usr/local/bin/lemongate origins) &&
printf '{\n  "host": "127.0.0.1",\n  "port": 13305,\n  "allowed_origins": "%s"\n}\n' "$LEMONADE_ORIGINS"
```

The setting is **`"allowed_origins": "https://…,https://…"`**: one quoted comma-separated string. `LEMONADE_ALLOWED_ORIGINS=…` is environment-file syntax and must **not** be pasted into JSON. Use all saved addresses; avoid `*`.

Stop Lemonade so it cannot overwrite the edit, then merge the printed fields into the existing file, keeping its other settings:

```bash
sudo systemctl stop lemond
sudoedit /var/lib/lemonade/config.json
```

Use the active configuration path found in step 1 if yours differs. If `LEMONADE_ALLOWED_ORIGINS` is already in `/etc/lemond.keys.env` or a systemd override, remove that variable; keep `LEMONADE_API_KEY` and `LEMONADE_ADMIN_API_KEY`. The old origins variable is [deprecated and can override JSON at startup](https://github.com/lemonade-sdk/lemonade/blob/v2026.50.10/docs/guide/configuration/README.md#allowed-origins).

```bash
sudo systemctl daemon-reload
sudo systemctl start lemond
systemctl --no-pager status lemond
sudo ss -ltnp
```

Keep native Lemonade and backend/control listeners on loopback, including any separate WebSocket listener. Open only LemonGate’s HTTPS port to the LAN ([firewall guidance](troubleshooting.md#open-the-https-port)). Refresh the browser after Lemonade’s HTTP listener is ready. Repeat this step whenever you change LemonGate’s addresses or port.

### 4. Verify native authentication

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

Return to [Trust and connect](install.md#5-trust-and-connect) once the checks pass.
