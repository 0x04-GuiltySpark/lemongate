# Upgrade and recovery

For guided upgrades, rerun the [README quickstart](../README.md#quick-start-or-upgrade) as the original installing user. It keeps the detected method and credentials, takes a private stopped-state backup and reinstalls the latest release even when the version is unchanged. Podman upgrades clone the container configuration to preserve its mounts; the previous stopped container is retained until you remove it after verification. Binary bundles and backups live under `~/.local/share/lemongate` (or `$XDG_DATA_HOME/lemongate`); the service is `systemctl --user status lemongate`.

The commands below are the **manual Podman process**. Run them as the original Podman user, from the installation directory. Allow a short interruption. For bind-mounted state or custom mounts, keep your existing paths.

## Guided installer recovery

On failure, the installer prints its private backup directory. If the new runtime could have changed state, it disables the new service and keeps the old container/bundle and snapshot for recovery. Do not restart an older version against unverified migrated state.

For a failed first setup, `~/.config/lemongate/install-pending` (under `$XDG_CONFIG_HOME` if set) records the backup. Restore/finish [native configuration](linux-server.md), inspect the retained gateway state and remove that marker only when ready to retry. The installer does not delete existing credentials or reset the volume.

For binary upgrade rollback, stop `lemongate.service`, move the failed `state` directory aside, and restore `state.tar` to the **original state path** so absolute credential paths still work. Restore the `current` symlink to the directory recorded in `previous-bundle.txt` and the backed-up user unit, then run `systemctl --user daemon-reload` and `systemctl --user enable --now lemongate`. Keep the failed state for diagnosis. Custom units and nonstandard native service paths use the manual process.

## 1. Back up

The example uses the named volume from [installation](install.md). Interactive setup keeps credentials in the state volume. If you use external secret files or an OIDC secret mount, [back them up separately](automation.md#back-up-external-secrets) and preserve those mounts. Backups contain passwords and CA private keys; keep them private and out of GitHub.

```bash
umask 077
BACKUP="$HOME/lemongate-backups/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$BACKUP" &&
  podman inspect --format '{{.Image}}' lemongate > "$BACKUP/previous-image.txt" &&
  podman stop lemongate &&
  podman volume export --output "$BACKUP/state.tar" lemongate-state &&
  tar -tf "$BACKUP/state.tar" > /dev/null &&
  podman start lemongate
```

Continue only if every command succeeded. The backup is taken with the service stopped; if an export/check fails, resolve it before replacement and use `podman start lemongate` to resume the unchanged service. Store the backup location privately. These [Podman volume exports](https://docs.podman.io/en/latest/markdown/podman-volume-export.1.html) include the complete state, rather than only its JSON configuration.

## 2. Replace the container

Choose a tag from [Releases](https://github.com/0x04-GuiltySpark/lemongate/releases) and read its migration notes. Replace `REPLACE_WITH_RELEASE_TAG` below, for example with `v0.5.0`:

```bash
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:REPLACE_WITH_RELEASE_TAG
podman pull "$IMAGE" &&
  podman stop lemongate &&
  podman rm lemongate &&
  podman run -d --name lemongate --restart unless-stopped --network host \
    -v lemongate-state:/state \
    "$IMAGE" run
podman logs --tail 100 lemongate
```

Keep the state volume and any external mount paths. Upgrades do not require `init`; interactive init is available when you deliberately want to change setup. The saved users and CA remain in place; normal certificate renewal keeps existing client trust.

## 3. Verify

After upgrading from v0.3.4 or earlier, log out and back in once to receive the twelve-hour browser session. Previously issued tokens keep their original expiry.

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
podman stop lemongate &&
  podman rm lemongate &&
  podman volume create "$RESTORE_VOLUME" &&
  podman volume import "$RESTORE_VOLUME" "$BACKUP/state.tar" &&
  podman run -d --name lemongate --restart unless-stopped --network host \
    -v "$RESTORE_VOLUME:/state" \
    "$OLD_IMAGE" run
```

After restoring:

- Use the restored volume in future upgrade/backup commands. Restore matching external secret files and their original mounts if the snapshot references them.
- Keep the failed state untouched until recovery is verified.
- Check credentials rotated since the snapshot against native Lemonade; the snapshot contains older users/session state.

Always restore into a new volume: [Podman import merges files](https://docs.podman.io/en/latest/markdown/podman-volume-import.1.html), leaving incompatible new files if used over migrated state.

## Migrate from external secret files

For an existing v0.2.0 installation:

1. Back up state **and external secrets**, then stop `lemongate`.
2. Pull v0.3.0 and repeat [interactive setup](install.md#2-run-interactive-setup) against the existing `lemongate-state` volume. Do not remove the volume.
3. Re-enter the exact native admin key and choose/confirm the browser password if the old files are unavailable. When readable credentials are retained, setup migrates them into managed state.
4. Recreate the service container using v0.3.0 and the same state volume. Its old image does not support the new managed-password format.
5. Verify browser login, native API-key access and the existing CA fingerprint before retiring the old host secret files/mount.

The interactive command needs no `/secrets` mount for re-entry. Extra OIDC client secrets still need their configured mount unless you deliberately move them. Backward rollback after migration requires the pre-upgrade state/secret snapshot; v0.2.0 cannot read a hash-only setup. Legacy file-based configurations continue working in v0.3.0 with their original mounts.
