# File-based setup for automation

The normal [interactive setup](install.md#2-run-interactive-setup) needs only the private state volume. Automation can still initialise a **new** installation from mounted secret files.

| File | Content |
| --- | --- |
| `secrets/lemonade-admin-key` | Chosen `LEMONADE_ADMIN_API_KEY` (use the same value in native Lemonade), at least 16 non-whitespace characters. |
| `secrets/portal-password` | Separate initial browser password for `admin`, at least 16 characters. |

First complete [service account setup](service-account.md) and define `lg`. Create the files under `/var/lib/lemongate/secrets` through your secret manager or a private editor, owned by `lemongate:lemongate`. Use directory mode 700 and file mode 600; each value occupies one line.

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:v0.6.0
lg podman volume create lemongate-state
lg podman run --rm --network host --hostname "$SERVER_NAME" \
  -v lemongate-state:/state -v "/var/lib/lemongate/secrets:/secrets:ro,Z" \
  "$IMAGE" init --port "$HTTPS_PORT" \
  --admin-key-file /secrets/lemonade-admin-key \
  --password-file /secrets/portal-password
lg podman create --name lemongate --network host \
  -v lemongate-state:/state -v "/var/lib/lemongate/secrets:/secrets:ro,Z" \
  "$IMAGE" run
```

Install/enable the user service from [manual installation](install.md#3-start-lemongate), keeping this container and its extra secret mount; skip that guide’s container-create command.

Next [install/configure native Lemonade](linux-server.md) with the same admin key, a different regular API key and the saved origin list before browser use. Remove `:Z` on hosts without SELinux.

File-based init refuses an existing configuration, preventing unattended identity replacement. Use `configure` for address changes or [interactive migration](upgrades.md#migrate-from-external-secret-files) to move credentials into state. Retain external mounts while configuration references them, including any OIDC client-secret file.

## Back up external secrets

The state backup in [upgrade and recovery](upgrades.md) does not include host-mounted files. Back those up too:

```bash
umask 077
lg tar -C /var/lib/lemongate -czf - secrets > "$BACKUP/secrets.tar.gz"
tar -tzf "$BACKUP/secrets.tar.gz" > /dev/null
```

Keep the original secret paths/mounts during container replacement. If restoring state that references `/secrets`, restore the matching secret snapshot and mount it at the same path.
