# Docker and Compose

These are alternatives to the guided rootless Podman setup. Use only one installation method.

## Compose

Run the repository's `compose.yml` from a normal account with Docker access. This is an alternative to the guided rootless installation:

```bash
export SERVER_NAME=$(hostname -s)
docker compose run --rm lemongate init --port 8443 \
  --alias "https://${SERVER_NAME}.local:8443" \
  --alias "https://${SERVER_NAME}.home.arpa:8443"
docker compose up -d
docker compose logs --tail 50
```

Host networking uses the configured port directly. Docker Desktop/Podman machine networking is outside this native-Linux setup.

## Rootful Docker

From an account with Docker access:

```bash
SERVER_NAME=$(hostname -s)
mkdir -p state
chmod 700 state
docker run --rm -it --network host --hostname "$SERVER_NAME" --user "$(id -u):$(id -g)" \
  -v "$PWD/state:/state" ghcr.io/streaming-tech/lemongate:latest init --port 8443
docker run -d --name lemongate --restart unless-stopped --network host \
  --user "$(id -u):$(id -g)" -v "$PWD/state:/state" \
  ghcr.io/streaming-tech/lemongate:latest run
```

Add the appropriate SELinux mount label on Fedora. This Docker installation is managed separately from the guided installer.
