# Upgrade and recovery

Upgrades are manual. Run these commands as the original Podman user, from the installation directory containing `secrets`. Allow a short interruption. For bind-mounted state or custom mounts, keep your existing paths.

## 1. Back up

The example uses the named volume from [installation](install.md). Include any extra private files referenced by your configuration. Backups contain passwords and CA private keys; keep them private and out of GitHub.

```bash
umask 077
BACKUP="$HOME/lemongate-backups/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$BACKUP" &&
  podman inspect --format '{{.Image}}' lemongate > "$BACKUP/previous-image.txt" &&
  podman stop lemongate &&
  podman volume export --output "$BACKUP/state.tar" lemongate-state &&
  tar -czf "$BACKUP/secrets.tar.gz" secrets &&
  tar -tf "$BACKUP/state.tar" > /dev/null &&
  tar -tzf "$BACKUP/secrets.tar.gz" > /dev/null &&
  podman start lemongate
```

Continue only if every command succeeded. The backup is taken with the service stopped; if an export/check fails, resolve it before replacement and use `podman start lemongate` to resume the unchanged service. Store the backup location privately. These [Podman volume exports](https://docs.podman.io/en/latest/markdown/podman-volume-export.1.html) include the complete state, rather than only its JSON configuration.

## 2. Replace the container

Choose a tag from [Releases](https://github.com/0x04-GuiltySpark/lemongate/releases) and read its migration notes. Replace `REPLACE_WITH_RELEASE_TAG` below, for example with `v0.2.0`:

```bash
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:REPLACE_WITH_RELEASE_TAG
podman pull "$IMAGE" &&
  podman stop lemongate &&
  podman rm lemongate &&
  podman run -d --name lemongate --restart unless-stopped --network host \
    -v lemongate-state:/state \
    -v "$PWD/secrets:/secrets:ro,Z" \
    "$IMAGE" run
podman logs --tail 100 lemongate
```

Keep the state volume, secret files and mount paths. **Do not run `init` again.** The saved users and CA remain in place; normal certificate renewal keeps existing client trust.

## 3. Verify

- Check container logs and browser login.
- Make a valid harness request.
- Confirm missing/wrong API keys are rejected.
- Keep the backup and previous image until these pass.

Native Lemonade is upgraded separately through its distro package. To change addresses or ports, follow [reconfiguration](usage.md#change-hostname-ip-or-port).

## Rollback

For an upgrade whose release notes explicitly confirm backward-compatible state, stop and remove the new container, then repeat the replacement command above using the image ID recorded in `previous-image.txt`. Reuse the same volume and secrets.

If state was migrated, or compatibility is uncertain, restore the pre-upgrade snapshot to a **new volume**, preserving the failed state for diagnosis. Stop the new container first. Set `BACKUP` to the directory created above, then:

```bash
OLD_IMAGE=$(cat "$BACKUP/previous-image.txt")
RESTORE_VOLUME="lemongate-restored-$(date -u +%Y%m%dT%H%M%SZ)"
RESTORE_DIR="$BACKUP/restored"
mkdir -m 700 "$RESTORE_DIR" &&
  tar -xzf "$BACKUP/secrets.tar.gz" -C "$RESTORE_DIR" &&
  podman stop lemongate &&
  podman rm lemongate &&
  podman volume create "$RESTORE_VOLUME" &&
  podman volume import "$RESTORE_VOLUME" "$BACKUP/state.tar" &&
  podman run -d --name lemongate --restart unless-stopped --network host \
    -v "$RESTORE_VOLUME:/state" \
    -v "$RESTORE_DIR/secrets:/secrets:ro,Z" \
    "$OLD_IMAGE" run
```

After restoring:

- Use the restored volume and secret directory in future upgrade/backup commands.
- Keep the failed state untouched until recovery is verified.
- Check credentials rotated since the snapshot against native Lemonade; the snapshot contains older users/session state.

Always restore into a new volume: [Podman import merges files](https://docs.podman.io/en/latest/markdown/podman-volume-import.1.html), leaving incompatible new files if used over migrated state.
