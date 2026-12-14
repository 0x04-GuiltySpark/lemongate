# File-based setup

For unattended **new** installations, provide private files instead of entering credentials interactively.

| File | Value |
| --- | --- |
| `secrets/lemonade-admin-key` | The same `LEMONADE_ADMIN_API_KEY` configured in native Lemonade. |
| `secrets/portal-password` | A separate browser password. |

Each value needs at least 16 characters on one line. First [create the service account](manual-account-setup.md).

From your normal server account, open a terminal as `lemongate`. Skip this step if you are already in that account:

```bash
sudo -H -u lemongate env \
  XDG_RUNTIME_DIR="/run/user/$(id -u lemongate)" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$(id -u lemongate)/bus" \
  bash -c 'cd "$HOME" && exec bash'
```

Copy the commands below into that new terminal. Run `exit` when finished to return to your normal account.

Create the files in `$HOME/secrets` with your secret manager or editor. Use mode `700` for the directory and `600` for the files.

```bash
SERVER_NAME=$(hostname -s)
IMAGE=ghcr.io/streaming-tech/lemongate:latest
podman run --rm --network host --hostname "$SERVER_NAME" \
  -v lemongate-state:/state -v "$HOME/secrets:/secrets:ro,Z" \
  "$IMAGE" init --port 8443 \
  --admin-key-file /secrets/lemonade-admin-key \
  --password-file /secrets/portal-password
podman create --name lemongate --network host \
  -v lemongate-state:/state -v "$HOME/secrets:/secrets:ro,Z" "$IMAGE" run
```

Enable the user service from [manual installation](install.md#3-start-lemongate), skipping its container-create command. Keep the secret mount during upgrades. Remove `:Z` on hosts without SELinux.

File-based `init` refuses an existing configuration. Use interactive [reconfiguration](install.md#reconfigure) to change credentials later.

## Back up external secrets

State-volume exports do not include host-mounted files. In the `lemongate` terminal, create a separate private backup:

```bash
umask 077
mkdir -p "$HOME/lemongate-backups"
tar -C "$HOME" -czf "$HOME/lemongate-backups/secrets.tar.gz" secrets
```

Restore these files at their original paths, with their original mounts, when restoring matching state.
