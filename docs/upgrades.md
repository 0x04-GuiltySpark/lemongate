# Upgrade and recovery

For server commands, first define `lg` from [service account setup](service-account.md#3-enable-startup-and-define-lg). It runs Podman and user services as `lemongate` using sudo.

After successful readiness, guided Podman upgrades remove stopped installer snapshots and unused LemonGate images. State volumes and private backups remain. Repull the prior image reference saved in `previous-image-reference.txt` if you need to restore a guided snapshot; images used by other containers are retained.

For guided upgrades, rerun the [README quickstart](../README.md#quick-start-or-upgrade) with sudo. It keeps the detected method, credentials and CA, takes a private stopped-state backup and reinstalls the latest release even when unchanged. Gateway commands always run as `lemongate`. Container upgrades explicitly recreate host networking and retain supported volume/bind mounts, read-only settings and SELinux labels; custom container options use the manual process.

The commands below are the **manual Podman process** for a service-account installation. Allow a short interruption. Keep existing state and external mount paths.

## Missing or stopped containers

Rerun the guided installer. Stopped containers and missing previous snapshots are supported. If the active container was removed, the installer reconstructs it from its saved layout and retained state. Without saved layout metadata, it can recover the default `lemongate-state` volume with state-managed credentials. Credentials, users and CA are kept; the installer does not run `init` during recovery.

Removing a container normally leaves its named volume intact. If the volume or configuration is also missing, restore a private backup. Custom mounts need their saved layout or manual restoration; setup stops rather than guessing them or silently creating a new identity.

## Guided installer recovery

On failure, the installer prints its private backup directory. If the new runtime could have changed state, it disables the new service and keeps the old container/bundle and snapshot for recovery. Do not restart an older version against unverified changed state.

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

Choose a tag from [Releases](https://github.com/0x04-GuiltySpark/lemongate/releases) and read its release notes. The example follows `latest`; choose an immutable tag from that page when you need a pinned deployment:

```bash
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:latest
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

- Check container logs and browser login.
- Make a valid harness request.
- Confirm missing/wrong API keys are rejected.
- Keep the backup and previous image until these pass.

Native Lemonade is upgraded separately through its distro package. To change addresses or ports, follow [reconfiguration](usage.md#change-hostname-ip-or-port).

## Rollback

For an upgrade whose release notes explicitly confirm backward-compatible state, stop and remove the new container, then repeat the replacement command above using the image ID recorded in `previous-image.txt`. Reuse the same volume and secrets.

If state compatibility is uncertain, restore the pre-upgrade snapshot to a **new volume**, preserving the failed state for diagnosis. Stop the new container first. Set `BACKUP` to the directory created above, then:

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

Always restore into a new volume: [Podman import merges files](https://docs.podman.io/en/latest/markdown/podman-volume-import.1.html), leaving incompatible new files if used over changed state.
