# Run commands as LemonGate

The installer creates a separate Linux user named `lemongate`. Its containers and files belong to that account, so your usual `podman ps` will not show them.

For a manual installation, [create the account first](manual-account-setup.md).

## Open a LemonGate terminal

From your normal server account, open a terminal as `lemongate`. Skip this step if you are already in that account:

```bash
sudo -H -u lemongate env \
  XDG_RUNTIME_DIR="/run/user/$(id -u lemongate)" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$(id -u lemongate)/bus" \
  bash -c 'cd "$HOME" && exec bash'
```

Copy the commands below into that new terminal. Run `exit` when finished to return to your normal account.

Common commands in that terminal:

```bash
systemctl --user status lemongate
podman logs --tail 100 lemongate
podman exec lemongate /usr/local/bin/lemongate origins
```

Type `exit` to return to your normal account. Host commands using `sudo`, such as configuring Lemonade or the firewall, belong in that normal terminal.

## File locations

| Item | Location |
| --- | --- |
| Account home and container storage | `/var/lib/lemongate` |
| User service | `/var/lib/lemongate/.config/systemd/user/lemongate.service` |
| Guided binary installation | `/opt/lemongate/current` |
| Binary state | `/var/lib/lemongate/.local/share/lemongate/state` |
| Guided installer backups | `/var/lib/private/lemongate-installer/backups` |
