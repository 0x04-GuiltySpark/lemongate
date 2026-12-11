# Install with rootless Podman

Run these steps on the Linux server, as your normal user, in one Bash terminal. The container targets amd64; [binary bundles](usage.md#linux-binary-bundle) also support arm64.

## 1. Prepare native Lemonade

Complete [native Linux setup](linux-server.md) first:

- Bind Lemonade to `127.0.0.1:13305`.
- Set distinct `LEMONADE_API_KEY` and `LEMONADE_ADMIN_API_KEY` values through its service environment.
- Check status and wait for the HTTP listener; an anonymous `/v1/models` request must return **401**.

For home discovery without router DNS, optionally [install Avahi](networking.md#install-avahi-on-the-server).

Choose the HTTPS port and detect the server name:

```bash
SERVER_NAME=$(hostname -s)
HTTPS_PORT=8443
IMAGE=ghcr.io/0x04-guiltyspark/lemongate:v0.2.0
```

Change `HTTPS_PORT` before continuing to use another unprivileged port, such as 9443.

## 2. Create secret files

Use at least 16 characters for each secret:

| File | Value to enter |
| --- | --- |
| `secrets/lemonade-admin-key` | The **exact existing `LEMONADE_ADMIN_API_KEY`** from native Lemonade’s environment. |
| `secrets/portal-password` | A **new, separate password** you choose for LemonGate’s browser user `admin`. |

The browser password is unrelated to either API key or your Linux password. Harnesses use the regular `LEMONADE_API_KEY` instead.

```bash
mkdir -p secrets
chmod 700 secrets
read -rs -p 'Existing LEMONADE_ADMIN_API_KEY value (same as native service): ' value; printf '%s' "$value" > secrets/lemonade-admin-key; unset value; echo
read -rs -p 'Choose a new LemonGate browser password for admin: ' value; printf '%s' "$value" > secrets/portal-password; unset value; echo
chmod 600 secrets/*
podman volume create lemongate-state
```

## 3. Initialise once

```bash
podman run --rm --network host --hostname "$SERVER_NAME" \
  -v lemongate-state:/state \
  -v "$PWD/secrets:/secrets:ro,Z" \
  "$IMAGE" init --port "$HTTPS_PORT" \
  --alias "https://${SERVER_NAME}.local:${HTTPS_PORT}" \
  --alias "https://${SERVER_NAME}.home.arpa:${HTTPS_PORT}" \
  --admin-key-file /secrets/lemonade-admin-key \
  --password-file /secrets/portal-password
```

Init prints the saved HTTPS addresses:

- The server hostname and, when available, its default-interface IPv4 address.
- The `.local` and `.home.arpa` aliases added above.

If no suitable IPv4 exists, setup keeps the hostname URLs only. Check the selected address on VPN/multihomed hosts; use [explicit addresses](usage.md#change-hostname-ip-or-port) if needed.

Avahi resolves `.local`; `.home.arpa` needs LAN DNS or hosts entries. See [name resolution](networking.md). Certificates cover configured addresses; they do not create DNS records.

## 4. Allow the addresses in Lemonade

Add the URLs printed by init to native Lemonade’s `allowed_origins`, then restart its service. Follow [the JSON configuration steps](linux-server.md#3-keep-the-listener-local-and-allow-the-proxy-origin).

Permit the selected HTTPS TCP port through your LAN firewall. Keep native Lemonade and backend ports on loopback. [Firewall examples](networking.md#firewall-and-laptop-checks).

## 5. Start LemonGate

```bash
podman run -d --name lemongate --restart unless-stopped --network host \
  -v lemongate-state:/state \
  -v "$PWD/secrets:/secrets:ro,Z" \
  "$IMAGE" run

podman ps -a
podman logs --tail 100 lemongate
```

Use the same user and Podman engine for every command. `docker logs` cannot inspect this rootless Podman container. [Troubleshooting](troubleshooting.md).

## 6. Trust and connect

[Export and trust the public CA](trust.md#first-laptop), then open a printed HTTPS URL. Log in as `admin` with your chosen browser password.

Use **Connect a harness** for the API URL and CA instructions. Supply the regular `LEMONADE_API_KEY` to the harness. [Harness setup](trust.md#connect-a-harness).

## Deployment notes

- Host networking uses the configured HTTPS port; `-p` mappings and `EXPOSE 8443` do not change it.
- Aliases require the default internal-CA TLS mode. Browser sessions are separate for each origin.
- `:Z` labels the secret mount for SELinux; omit it on hosts without SELinux.
- Container UID 0 maps to your unprivileged host account under rootless Podman. No privileged mode or runtime socket is required.
- Other options: [rootful Docker](usage.md#rootful-docker), [Compose](usage.md#compose), [native binaries](usage.md#linux-binary-bundle).
