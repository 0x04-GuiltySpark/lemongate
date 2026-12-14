# Create the service account manually

Skip this page if you used the guided installer. Run these commands from your normal sudo-capable server account.

## 1. Install Podman

Run the command for your distribution. Skip this step for a binary-only installation.

```bash
sudo dnf install podman shadow-utils       # Fedora/RHEL
sudo apt install podman uidmap             # Debian/Ubuntu
sudo pacman -S --needed podman shadow      # Arch
sudo zypper install podman shadow          # openSUSE
```

## 2. Create the account

```bash
getent passwd lemongate || sudo useradd --user-group --create-home \
  --home-dir /var/lib/lemongate --shell /usr/sbin/nologin lemongate
sudo chmod 700 /var/lib/lemongate
```

This is a service account, not another personal login. If it already exists, check its home is `/var/lib/lemongate`.

Podman also needs subordinate user/group IDs. `useradd` usually assigns them. If either file below has no `lemongate` entry with at least 65,536 IDs, use the allocation commands after it:

```bash
grep '^lemongate:' /etc/subuid /etc/subgid
```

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

Allocate IDs before starting any containers. Binary-only installations do not need these mappings.

## 3. Enable startup at boot

```bash
sudo loginctl enable-linger lemongate
sudo systemctl start "user@$(id -u lemongate).service"
```

This lets the account's services run after reboot and when nobody is logged in.

Next: [manual Podman installation](install.md) or [binary installation](binary.md).
