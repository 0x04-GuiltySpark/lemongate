# Upgrade and recovery

## Guided upgrade

From your normal server account, rerun the installer:

```bash
curl -fsSL --proto '=https' --tlsv1.2 \
  https://raw.githubusercontent.com/Streaming-Tech/lemongate/master/install.sh | sudo bash
```

It keeps your installation method, credentials, settings and CA, takes a private backup and restarts the service. State volumes are retained when old containers/images are removed.

If an upgrade fails, use the backup path printed by the installer. Keep that backup and the failed state while investigating. Missing containers can be recreated by rerunning the installer if their saved state remains.

## Manual Podman upgrade

The steps below use the default `lemongate-state` volume. Keep your actual volume and any external secret mounts if they differ.

From your normal server account, open a terminal as `lemongate`. Skip this step if you are already in that account:

```bash
sudo -H -u lemongate env \
  XDG_RUNTIME_DIR="/run/user/$(id -u lemongate)" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$(id -u lemongate)/bus" \
  bash -c 'cd "$HOME" && exec bash'
```

Copy the commands below into that new terminal. Run `exit` when finished to return to your normal account.

## 1. Back up

```bash
umask 077
BACKUP="$HOME/lemongate-backups/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$BACKUP" &&
  podman inspect --format '{{.Image}}' lemongate > "$BACKUP/previous-image.txt" &&
  systemctl --user stop lemongate &&
  podman volume export lemongate-state > "$BACKUP/state.tar" &&
  tar -tf "$BACKUP/state.tar" > /dev/null &&
  systemctl --user start lemongate
printf 'Backup: %s\n' "$BACKUP"
```

Continue only if every command succeeded. If export fails, resolve it before upgrading; `systemctl --user start lemongate` resumes the unchanged service. [Back up external secrets separately](automation.md#back-up-external-secrets).

## 2. Replace the container

Still in the same `lemongate` terminal:

```bash
IMAGE=ghcr.io/streaming-tech/lemongate:latest
podman pull "$IMAGE" &&
  systemctl --user stop lemongate &&
  podman rm lemongate &&
  podman create --name lemongate --network host \
    -v lemongate-state:/state "$IMAGE" run &&
  systemctl --user start lemongate
podman logs --tail 100 lemongate
```

Use a tag from [Releases](https://github.com/Streaming-Tech/lemongate/releases) instead of `latest` to pin a version. Do not delete the state volume or run `init` for a normal upgrade.

## 3. Verify

Check browser login and a real API-client request before removing the backup. Existing CA trust should continue working. Upgrade native Lemonade separately through its package manager.

## Rollback

Use a previous image directly only when its release notes confirm state compatibility. Otherwise restore the backup into a **new volume**, keeping the failed state untouched.

In a `lemongate` terminal, enter the backup directory printed earlier:

```bash
read -r -p 'Backup directory: ' BACKUP
OLD_IMAGE=$(cat "$BACKUP/previous-image.txt")
RESTORE_VOLUME="lemongate-restored-$(date -u +%Y%m%dT%H%M%SZ)"
systemctl --user stop lemongate &&
  podman rm lemongate &&
  podman volume create "$RESTORE_VOLUME" &&
  podman volume import "$RESTORE_VOLUME" - < "$BACKUP/state.tar" &&
  podman create --name lemongate --network host \
    -v "$RESTORE_VOLUME:/state" "$OLD_IMAGE" run &&
  systemctl --user start lemongate
```

Use the restored volume in later backup/upgrade commands. Restore matching external secret files and mounts, and check keys changed since the backup. Importing over an existing volume merges files, so it is not a reliable rollback.

Binary installations: stop the service, preserve the failed state, restore the snapshot to its original path, restore the previous bundle's `/opt/lemongate/current` link and user unit, then reload/start the service. The installer backup records these paths.
