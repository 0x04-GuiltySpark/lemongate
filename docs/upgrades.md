# Upgrade and recovery

For server commands, first define `lg` from [service account setup](service-account.md#3-enable-startup-and-define-lg). It runs Podman and user services as `lemongate` using sudo. Existing personal-account installations must [migrate first](upgrades.md#move-an-existing-installation-to-the-service-account).

For guided upgrades, rerun the [README quickstart](../README.md#quick-start-or-upgrade) with sudo. It keeps the detected method, credentials and CA, takes a private stopped-state backup and reinstalls the latest release even when unchanged. Gateway commands always run as `lemongate`. Container upgrades explicitly recreate host networking and retain supported volume/bind mounts, read-only settings and SELinux labels; custom container options use the manual process.

The commands below are the **manual Podman process** for a service-account installation. Allow a short interruption. Keep existing state and external mount paths.

## Move an existing installation to the service account

Run the guided installer with sudo from the original owner's account. It detects that owner through `SUDO_USER`, checks the old installation and asks before migrating. When running directly as root or from another admin account, use a locally saved installer:

```bash
sudo bash ./install.sh --migrate-user PREVIOUS_OWNER
```

Supported migrations preserve the installation method, managed admin key, browser identity and CA. The installer stops the old service/container, takes a private backup, copies state to `lemongate`, then verifies HTTPS before completing. Original state remains untouched and the old copy stays stopped with automatic restart disabled. Do not run both copies. Rootless container storage is exported/imported between accounts; never recursively change ownership of the old Podman store.

Automatic migration accepts a named `/state` volume with state-managed credentials, or a standard installer-managed binary installation. Extra mounts, external credentials, custom TLS/provider configuration, nonstandard paths and unmanaged units require a reviewed manual migration. The installer refuses these layouts before stopping the old service. For old `/secrets` installations, first use [interactive migration](#migrate-from-external-secret-files) under the **old owner**, then rerun the installer.

If migration fails, the installer attempts to resume the unchanged original and leaves a destination `install-pending` marker plus backup. Resolve the destination and inspect the printed backup before retrying; do not delete the original volume or CA.

## Fresh install instead of migration

To retire a previous personal-account install and discard a partial service-account setup, run a downloaded installer explicitly with:

```bash
sudo bash ./install.sh --fresh
```

It prompts for credentials again, stops/retires the personal gateway, and archives the service-account home and installer metadata under the printed private backup directory. Native Lemonade and its model storage remain installed; the new setup writes the keys/settings you choose. The gateway starts with a **new CA**, so update laptop/harness trust afterwards. Subsequent upgrades use the installer **without `--fresh`**.

## Guided installer recovery

On failure, the installer prints its private backup directory. If the new runtime could have changed state, it disables the new service and keeps the old container/bundle and snapshot for recovery. Do not restart an older version against unverified migrated state.

For a failed first setup, `/etc/lemongate/install-pending` records the backup. Restore/finish [native configuration](linux-server.md), inspect the retained gateway state and remove that marker only when ready to retry. The installer does not delete existing credentials or reset the volume.

For binary upgrade rollback, run `lg systemctl --user stop lemongate.service`, move the failed `state` directory aside, and restore `state.tar` to the **original state path** so absolute credential paths still work. Restore the `/opt/lemongate/current` symlink to the directory recorded in `previous-bundle.txt` and the backed-up user unit, then run `lg systemctl --user daemon-reload` and `lg systemctl --user enable --now lemongate`. Keep the failed state for diagnosis. Custom units and nonstandard native service paths use the manual process.

## 1. Back up

The example uses the named volume from [installation](install.md). Interactive setup keeps credentials in the state volume. If you use external secret files or an OIDC secret mount, [back them up separately](automation.md#back-up-external-secrets) and preserve those mounts. Backups contain passwords and CA private keys; keep them private and out of GitHub.

```bash
umask 077
BACKUP="$HOME/lemongate-backups/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$BACKUP" &&
  lg podman inspect --format '{{.Image}}' lemongate > "$BACKUP/previous-image.txt" &&
  lg systemctl --user stop lemongate &&
  lg podman volume export lemongate-state > "$BACKUP/state.tar" &&
  tar -tf "$BACKUP/state.tar" > /dev/null &&
  lg systemctl --user start lemongate
```

Continue only if every command succeeded. The backup is taken with the service stopped; if an export/check fails, resolve it before replacement and use `lg systemctl --user start lemongate` to resume the unchanged service. Store the backup location privately. These [Podman volume exports](https://docs.podman.io/en/latest/markdown/podman-volume-export.1.html) include the complete state, rather than only its JSON configuration.

## 2. Replace the container

Choose a tag from [Releases](https://github.com/0x04-GuiltySpark/lemongate/releases) and read its migration notes. Replace `REPLACE_WITH_RELEASE_TAG` below, for example with `v0.6.0`:

```bash
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:REPLACE_WITH_RELEASE_TAG
lg podman pull "$IMAGE" &&
  lg systemctl --user stop lemongate &&
  lg podman rm lemongate &&
  lg podman create --name lemongate --network host \
    -v lemongate-state:/state \
    "$IMAGE" run &&
  lg systemctl --user start lemongate
lg podman logs --tail 100 lemongate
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
lg systemctl --user stop lemongate &&
  lg podman rm lemongate &&
  lg podman volume create "$RESTORE_VOLUME" &&
  lg podman volume import "$RESTORE_VOLUME" - < "$BACKUP/state.tar" &&
  lg podman create --name lemongate --network host \
    -v "$RESTORE_VOLUME:/state" \
    "$OLD_IMAGE" run &&
  lg systemctl --user start lemongate
```

After restoring:

- Use the restored volume in future upgrade/backup commands. Restore matching external secret files and their original mounts if the snapshot references them.
- Keep the failed state untouched until recovery is verified.
- Check credentials rotated since the snapshot against native Lemonade; the snapshot contains older users/session state.

Always restore into a new volume: [Podman import merges files](https://docs.podman.io/en/latest/markdown/podman-volume-import.1.html), leaving incompatible new files if used over migrated state.

## Migrate from external secret files

For an existing external-secret installation, run these steps as its current owner. If that is your personal account, use plain `podman` and its current service commands during this step; migrate the account afterwards.

1. Back up state **and external secrets**, then stop `lemongate`.
2. Pull a current release and repeat [interactive setup](install.md#2-run-interactive-setup) against the existing `lemongate-state` volume, using commands for the current owner. Do not remove the volume.
3. Re-enter the exact native admin key and choose/confirm the browser password if the old files are unavailable. When readable credentials are retained, setup migrates them into managed state.
4. Recreate the service container using that release and the same state volume. Its old image does not support the new managed-password format.
5. Verify browser login, native API-key access and the existing CA fingerprint before retiring the old host secret files/mount.

The interactive command needs no `/secrets` mount for re-entry. Extra OIDC client secrets still need their configured mount unless you deliberately move them. Backward rollback after migration requires the pre-upgrade state/secret snapshot; v0.2.0 cannot read a hash-only setup. Legacy file-based configurations continue working in v0.3.0 with their original mounts.
