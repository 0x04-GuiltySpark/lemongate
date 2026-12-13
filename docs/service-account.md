# Service account

Host setup requires **sudo or root**. LemonGate runs as its own unprivileged `lemongate` account; native Lemonade keeps its separate `lemonade` account. The guided installer performs these steps automatically.

## 1. Install Podman

Use your distribution's configured repositories:

```bash
sudo dnf install podman shadow-utils       # Fedora/RHEL
sudo apt install podman uidmap             # Debian/Ubuntu
sudo pacman -S --needed podman shadow      # Arch
sudo zypper install podman shadow          # openSUSE
```

Run only the command for your distro. Binary-only installations can skip Podman and the subordinate-ID steps below.

## 2. Create the account

```bash
getent passwd lemongate || sudo useradd --user-group --create-home \
  --home-dir /var/lib/lemongate --shell /usr/sbin/nologin lemongate
```

The new account has no usable password and no interactive login. If it already exists, check its home is `/var/lib/lemongate`; do not repurpose an unrelated account.

Podman needs subordinate UIDs/GIDs. `useradd` normally assigns them. The following fills missing mappings using a range above existing allocations in **both** files:

```bash
sudo touch /etc/subuid /etc/subgid
SUBID_START=$(awk -F: 'BEGIN {n=100000} NF==3 && $2+$3>n {n=$2+$3} END {printf "%.0f\n", n}' /etc/subuid /etc/subgid)
SUBID_END=$((SUBID_START + 65535))
if ((SUBID_END >= 4294967295)); then
  echo 'No subordinate ID range available; stop here.'
else
  for MAP in subuid subgid; do
    if ! awk -F: -v uid="$(id -u lemongate)" '$1=="lemongate" || $1==uid {if ($3>=65536) found=1} END {exit !found}' "/etc/$MAP"; then
      sudo usermod "--add-${MAP}s" "$SUBID_START-$SUBID_END" lemongate
    fi
  done
fi
```

Do this before first using Podman. Stop if allocation fails; do not change mappings underneath running containers.

## 3. Enable startup and define `lg`

```bash
sudo chmod 700 /var/lib/lemongate
sudo loginctl enable-linger lemongate
sudo systemctl start "user@$(id -u lemongate).service"

lg() {
  local uid
  uid=$(id -u lemongate) || return
  sudo -H -u lemongate env \
    XDG_RUNTIME_DIR="/run/user/$uid" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$uid/bus" \
    sh -c 'cd "$HOME" && exec "$@"' sh "$@"
}

lg systemctl --user show-environment >/dev/null
lg podman info --format '{{.Host.Security.Rootless}}'
```

Expect `true` from Podman. `lg` runs commands as the service account; `lg podman` is **rootless**, unlike `sudo podman`. Define this function again when opening a new terminal for the other guides. Lingering starts the account's services at boot and keeps them running after logout.

## Paths and daily commands

| Purpose | Location |
| --- | --- |
| Account home and rootless container storage | `/var/lib/lemongate` |
| Binary state | `/var/lib/lemongate/.local/share/lemongate/state` |
| User service | `/var/lib/lemongate/.config/systemd/user/lemongate.service` |
| Guided installer metadata | `/etc/lemongate` |
| Guided installer private backups | `/var/lib/private/lemongate-installer/backups` |
| Guided binary releases/current link | `/opt/lemongate` |

```bash
lg systemctl --user status lemongate
lg podman logs --tail 100 lemongate
lg podman exec lemongate /usr/local/bin/lemongate origins
```

Your own `podman ps` will not list the service account's containers. For older installations under your personal account, follow [migration](upgrades.md#move-an-existing-installation-to-the-service-account) before switching commands.
