# Address and configuration options

## Change hostname, IP or port

Back up [the state](upgrades.md#1-back-up) first.

From your normal server account, open a terminal as `lemongate`. Skip this step if you are already in that account:

```bash
sudo -H -u lemongate env \
  XDG_RUNTIME_DIR="/run/user/$(id -u lemongate)" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$(id -u lemongate)/bus" \
  bash -c 'cd "$HOME" && exec bash'
```

Copy the commands below into that new terminal. Run `exit` when finished to return to your normal account.

To refresh the hostname/IP and choose a new port:

```bash
SERVER_NAME=$(hostname -s)
IMAGE=$(podman inspect --format '{{.Image}}' lemongate)
systemctl --user stop lemongate &&
  podman run --rm --network host --hostname "$SERVER_NAME" \
    -v lemongate-state:/state "$IMAGE" configure --auto --port 9443 && \
  systemctl --user start lemongate
exit
```

`--auto` replaces saved aliases with the detected short hostname and IP. To keep `.local`, `.home.arpa` or custom names, use [an explicit alias list](networking.md#add-names-to-an-existing-installation).

Update native Lemonade's `allowed_origins`, firewall port and client URLs before using the new address.

| Option | Effect |
| --- | --- |
| `--origin`, `--alias` | Explicit HTTPS URLs, including ports. Do not combine with `--port`. |
| `--alias` | Replaces the alias list; include every name to keep. |
| No `--alias` | Keeps existing aliases. |
| `--clear-aliases` | Removes aliases. |

## Other options

- [Binary bundles and offline images](binary.md).
- [Docker and Compose](docker.md).
- [Optional OIDC login](oidc.md).
- [API Console](api-console.md).
