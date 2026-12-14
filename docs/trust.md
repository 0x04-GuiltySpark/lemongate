# Trust HTTPS and connect clients

LemonGate creates HTTPS certificates using its own local certificate authority (CA). Trust the **public CA certificate** on your laptop so browsers and API clients can verify the server.

## First laptop

From your **normal sudo-capable server account**, export the public certificate to your home directory. This command runs Podman as `lemongate`; it needs no shell helper:

```bash
sudo -H -u lemongate env \
  XDG_RUNTIME_DIR="/run/user/$(id -u lemongate)" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$(id -u lemongate)/bus" \
  sh -c 'cd "$HOME" && exec podman exec lemongate /usr/local/bin/lemongate export-ca' \
  > "$HOME/lemongate-root.crt"
openssl x509 -in "$HOME/lemongate-root.crt" -noout -fingerprint -sha256
```

For a binary installation, replace the export command with:

```bash
sudo -H -u lemongate /opt/lemongate/current/bin/lemongate export-ca \
  --state /var/lib/lemongate/.local/share/lemongate/state > "$HOME/lemongate-root.crt"
openssl x509 -in "$HOME/lemongate-root.crt" -noout -fingerprint -sha256
```

On the **laptop**, copy it using the same SSH account that exported it:

```bash
read -r -p 'SSH user@server: ' SSH_SERVER
scp "${SSH_SERVER}:lemongate-root.crt" ./lemongate-root.crt
openssl x509 -in ./lemongate-root.crt -noout -fingerprint -sha256
```

Compare the fingerprint with the server before trusting it. Share only this public certificate, never the private state directory.

## System and browser trust

Install the certificate on your **laptop**, using administrator access where needed:

| Platform | Install the public root |
| --- | --- |
| Fedora/RHEL | Copy to `/etc/pki/ca-trust/source/anchors/lemongate.crt`, then run `sudo update-ca-trust`. |
| Debian/Ubuntu | Copy to `/usr/local/share/ca-certificates/lemongate.crt`, then run `sudo update-ca-certificates`. |
| macOS | Import in Keychain Access and trust it for SSL after checking its fingerprint. |
| Windows | Import into your user's Trusted Root Certification Authorities store. |

Some browsers and runtimes use separate trust stores. Check the browser **and** your API client. Use one of the exact hostname/IP addresses printed by setup.

## Connect a harness

Open `/_lemongate/connect` on your LemonGate HTTPS address for the API URL and CA fingerprint. Configure your client with:

| Setting | Value |
| --- | --- |
| Base URL | `https://YOUR_SERVER:YOUR_PORT/v1` |
| API key | `LEMONADE_API_KEY`, not the admin key or browser password. |
| CA | The public certificate copied above. |

For a client that accepts a CA file directly, keep it somewhere stable:

```bash
mkdir -p "$HOME/.config/lemongate"
cp ./lemongate-root.crt "$HOME/.config/lemongate/root.crt"
```

| Runtime/client | Common setting |
| --- | --- |
| Node.js | `NODE_EXTRA_CA_CERTS="$HOME/.config/lemongate/root.crt"` |
| Python HTTPX | `SSL_CERT_FILE="$HOME/.config/lemongate/root.crt"` |
| Python Requests | `REQUESTS_CA_BUNDLE="$HOME/.config/lemongate/root.crt"` |

Set the applicable variable before starting the client. Follow its own CA instructions if it uses a custom TLS client. For tools that also call public services, add this CA to their trust rather than replacing their entire certificate bundle.

## Test an API request

On the laptop, enter a saved HTTPS address and the regular key:

```bash
read -r -p 'LemonGate HTTPS address: ' LEMONGATE_URL
read -rs -p 'Regular Lemonade API key: ' key; echo
printf 'header = "Authorization: Bearer %s"\n' "$key" | \
  curl --config - --fail-with-body --cacert "$HOME/.config/lemongate/root.crt" \
    "${LEMONGATE_URL%/}/v1/models"
unset key
```

Keep the server's state volume during upgrades. Normal certificate renewal preserves the CA; replacing the CA requires trusting the new certificate on each device.
