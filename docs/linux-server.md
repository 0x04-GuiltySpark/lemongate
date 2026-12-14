# Configure native Lemonade

**The guided installer handles this configuration.** This page is for manual setup of the native `lemond` system service. First [initialise LemonGate](install.md#2-run-interactive-setup) and choose its credentials.

## Install the native package

Follow the [official Linux guide](https://lemonade-server.ai/docs/guide/install/linux/) for your distribution:

| Distribution | Installation source |
| --- | --- |
| [Ubuntu](https://lemonade-server.ai/docs/guide/install/ubuntu/) | Lemonade's PPA and `apt`. |
| [Debian](https://lemonade-server.ai/docs/guide/install/debian/) | The matching `.deb`; follow its dependency/backports instructions. |
| [Fedora](https://lemonade-server.ai/docs/guide/install/fedora/) | The RPM built for your Fedora release, installed with `dnf`. |
| [Arch](https://lemonade-server.ai/docs/guide/install/arch/) | `sudo pacman -S lemonade-server`; use the system service for this guide. |

Prefer a native package over Snap or Docker so Lemonade can use host GPU drivers, downloaded runtimes and Podman backends directly. Install requested host packages from your normal sudo account.

Run the remaining commands from **your normal server account**, not the `lemongate` terminal.

## 1. Find the configuration file

```bash
sudo systemctl enable --now lemond
sudo journalctl -u lemond -b --no-pager | grep -F 'Config dir:'
```

The packaged system service normally uses `/var/lib/lemonade/config.json`. Use the directory printed by the log if it differs. Model downloads and the `lemonade` account's home are separate from this configuration directory.

## 2. Set both API keys

Use the keys chosen during LemonGate setup. Create or edit the private environment file:

```bash
sudo test -e /etc/lemond.keys.env || sudo install -m 600 /dev/null /etc/lemond.keys.env
sudo chmod 600 /etc/lemond.keys.env
sudoedit /etc/lemond.keys.env
```

Enter your real values:

```ini
LEMONADE_API_KEY=YOUR_REGULAR_API_KEY
LEMONADE_ADMIN_API_KEY=YOUR_DIFFERENT_ADMIN_API_KEY
```

Run `sudo systemctl edit lemond` and add:

```ini
[Service]
EnvironmentFile=/etc/lemond.keys.env
```

Both keys must be set to different values. The regular key goes in API clients; the admin key must match LemonGate's setup. These are environment variables, **not** `config.json` fields.

## 3. Keep the listener local and allow the proxy origin

From your normal server terminal, print LemonGate's saved origin list:

```bash
sudo -H -u lemongate env \
  XDG_RUNTIME_DIR="/run/user/$(id -u lemongate)" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$(id -u lemongate)/bus" \
  sh -c 'cd "$HOME" && exec podman exec lemongate /usr/local/bin/lemongate origins'
```

For a binary installation, use this command instead:

```bash
sudo -H -u lemongate /opt/lemongate/current/bin/lemongate origins \
  --state /var/lib/lemongate/.local/share/lemongate/state
```

Stop Lemonade and edit its JSON configuration:

```bash
sudo systemctl stop lemond
sudoedit /var/lib/lemonade/config.json
```

Merge these fields into the file, preserving other settings. Replace the origin placeholder with the entire comma-separated output above:

```json
{
  "host": "127.0.0.1",
  "port": 13305,
  "allowed_origins": "PASTE_LEMONGATE_ORIGINS_HERE"
}
```

`allowed_origins` is one JSON string, not an array or an environment-variable assignment. Use the saved addresses rather than `*`. If you changed Lemonade's port, keep its port and LemonGate's upstream in agreement.

## 4. Verify native authentication

```bash
sudo systemctl daemon-reload
sudo systemctl start lemond
sudo systemctl --no-pager status lemond
```

Lemonade takes a moment to open its listener. This check retries during startup and should print **401**:

```bash
curl -s --retry 10 --retry-connrefused --retry-delay 1 \
  --connect-timeout 2 --max-time 5 \
  -o /dev/null -w '%{http_code}\n' http://127.0.0.1:13305/v1/models
```

Check the regular key next; it should return JSON:

```bash
read -rs -p 'Regular Lemonade API key: ' key; echo
printf 'header = "Authorization: Bearer %s"\n' "$key" | \
  curl --config - --fail-with-body http://127.0.0.1:13305/v1/models
unset key
```

For connection failures, inspect `sudo journalctl -u lemond -n 50 --no-pager`. For user services or standalone processes, use [Lemonade's configuration guide](https://lemonade-server.ai/docs/guide/configuration/) rather than assuming the system-service paths above.

Next: [trust the CA and connect](trust.md). Open only LemonGate's HTTPS port to the LAN, keeping native API/backend listeners on loopback.
