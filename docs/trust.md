# Trust HTTPS and connect clients

LemonGate creates HTTPS certificates using its own local certificate authority (CA). Trust the **public CA certificate** on your laptop so browsers and API clients can verify the server.

## Set up a harness from the menu

1. Sign in to LemonGate in your browser.
2. Open the green corner leaf → **Connect a harness**.
3. Download `lemongate-root.crt`, choose your harness and follow the generated instructions. [Five harness recipes](harnesses.md) are also available on this website.

The download requires a browser login; an API key alone cannot access it. It contains only the public certificate, never the CA private key.

If the browser shows a certificate warning, verify the server’s identity through a trusted channel before entering credentials or installing its CA. [SSH export](troubleshooting.md#export-the-ca-over-ssh-fallback) is an optional fallback for this check or when you prefer the shell.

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

Use **Connect a harness** in the corner menu for the CA download, API URL, fingerprint and client instructions. Configure your client with:

| Setting | Value |
| --- | --- |
| Base URL | `https://YOUR_SERVER:YOUR_PORT/v1` |
| API key | `LEMONADE_API_KEY`, not the admin key or browser password. |
| CA | The certificate downloaded from the browser. |

Keep the downloaded file somewhere stable. From the folder where you saved `lemongate-root.crt`:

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
