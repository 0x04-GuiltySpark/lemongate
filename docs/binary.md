# Binary bundles and offline images

## Linux binary bundle

Download the matching bundle and `SHA256SUMS` from [Releases](https://github.com/Streaming-Tech/lemongate/releases). From your normal server account, verify and install it:

```bash
read -r -p 'Downloaded release tag: ' RELEASE_TAG
BUNDLE="lemongate_${RELEASE_TAG#v}_linux_$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')"
sha256sum --ignore-missing --check SHA256SUMS && \
  tar -xzf "$BUNDLE.tar.gz" && \
  sudo install -d -m 755 /opt/lemongate && \
  sudo cp -a "$BUNDLE" "/opt/lemongate/bundle-${RELEASE_TAG}" && \
  sudo chown -R root:root "/opt/lemongate/bundle-${RELEASE_TAG}" && \
  sudo chmod -R a+rX "/opt/lemongate/bundle-${RELEASE_TAG}" && \
  sudo ln -sfn "/opt/lemongate/bundle-${RELEASE_TAG}" /opt/lemongate/current && \
  sudo install -d -m 700 /etc/lemongate && \
  printf 'binary\n' | sudo tee /etc/lemongate/install-method >/dev/null
```

First [create the service account](manual-account-setup.md).

From your normal server account, open a terminal as `lemongate`. Skip this step if you are already in that account:

```bash
sudo -H -u lemongate env \
  XDG_RUNTIME_DIR="/run/user/$(id -u lemongate)" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$(id -u lemongate)/bus" \
  bash -c 'cd "$HOME" && exec bash'
```

Copy the commands below into that new terminal. Run `exit` when finished to return to your normal account.

Keep all three bundled executables together:

```bash
mkdir -p "$HOME/.local/share/lemongate" "$HOME/.config/systemd/user"
/opt/lemongate/current/bin/lemongate init \
  --state "$HOME/.local/share/lemongate/state" --port 8443
cat > "$HOME/.config/systemd/user/lemongate.service" <<'UNIT'
# Managed by LemonGate install.sh
[Unit]
Description=LemonGate secure Lemonade portal
[Service]
ExecStart=/opt/lemongate/current/bin/lemongate run --state /var/lib/lemongate/.local/share/lemongate/state
Restart=always
RestartSec=5
TimeoutStopSec=30
[Install]
WantedBy=default.target
UNIT
systemctl --user daemon-reload
systemctl --user enable --now lemongate
exit
```

Then [configure native Lemonade](linux-server.md) and [trust the CA](trust.md).

## Container archive fallback

If registry access is unavailable, download the image archive and `SHA256SUMS` from the same release. Copy both into `/var/lib/lemongate`, owned by `lemongate`, then open a LemonGate terminal:

From your normal server account, open a terminal as `lemongate`. Skip this step if you are already in that account:

```bash
sudo -H -u lemongate env \
  XDG_RUNTIME_DIR="/run/user/$(id -u lemongate)" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$(id -u lemongate)/bus" \
  bash -c 'cd "$HOME" && exec bash'
```

Copy the following commands into that terminal; use `exit` when finished.

```bash
read -r -p 'Downloaded release tag: ' RELEASE_TAG
sha256sum --ignore-missing --check SHA256SUMS && \
  podman load < "lemongate_${RELEASE_TAG#v}_linux_amd64_image.tar.gz" && \
  podman tag "ghcr.io/streaming-tech/lemongate:${RELEASE_TAG}" \
  ghcr.io/streaming-tech/lemongate:latest
```

Continue with [manual installation](install.md).
