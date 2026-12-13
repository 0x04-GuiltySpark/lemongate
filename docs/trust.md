# Trust your LemonGate CA

For server commands, first define `lg` from [service account setup](service-account.md#3-enable-startup-and-define-lg). It runs Podman and user services as `lemongate` using sudo. Existing personal-account installations must [migrate first](upgrades.md#move-an-existing-installation-to-the-service-account).

The CA certificate tells your laptop which server to trust. It is public and does **not** grant access to Lemonade. Your API key or browser login is still required.

## First laptop

On the server, export the **public** root:

```bash
lg podman exec lemongate /usr/local/bin/lemongate export-ca > lemongate-root.crt
```

Copy it to your laptop using an already trusted SSH connection:

```bash
scp your-server:~/lemongate-root.crt ./lemongate-root.crt
openssl x509 -in lemongate-root.crt -noout -fingerprint -sha256
```

Compare the fingerprint with a trusted server console. An authenticated download page is convenient once trust exists; it cannot authenticate the first connection on its own. Do not use `curl -k`, disable verification or install a certificate from an unverified server.

## Connect a harness

1. Open one of the HTTPS URLs printed during setup and log in as `admin`.
2. Open `/_lemongate/connect` on the same HTTPS address for **Connect a harness**, with the CA fingerprint and API URL.
3. Use the printed OpenAI-compatible URL ending in `/v1` as the harness base URL.
4. Supply native `LEMONADE_API_KEY`, never `LEMONADE_ADMIN_API_KEY` or the browser password.

The page uses whichever hostname/IP you opened. Both require CA trust; browser cookies remain separate per origin. Harness keys allow inference/discovery, including automatic model loading. Use browser administration for explicit model/backend management and MCP.

## Per-harness trust

Keep the certificate in a stable location:

```bash
mkdir -p "$HOME/.config/lemongate"
cp lemongate-root.crt "$HOME/.config/lemongate/root.crt"
export NODE_EXTRA_CA_CERTS="$HOME/.config/lemongate/root.crt"
```

Start the Node/Bun harness after setting its CA environment. Actual support depends on its runtime; use its documented CA option if it supplies a custom TLS client. For Python clients using HTTPX:

```bash
export SSL_CERT_FILE="$HOME/.config/lemongate/root.crt"
```

A replacement CA bundle can remove trust in public services. If the harness also connects to public providers, use its documented additional-CA setting or a combined bundle instead. Requests-based Python clients use `REQUESTS_CA_BUNDLE`; it is not a universal Python switch.

Verify with a harmless model-list request. The key stays out of shell history:

```bash
read -rs -p 'Lemonade API key: ' LEMONADE_API_KEY; echo
export LEMONADE_API_KEY
read -r -p 'Server hostname or IP (from setup): ' SERVER_NAME
read -r -p 'Server HTTPS port (from setup): ' HTTPS_PORT
curl --cacert "$HOME/.config/lemongate/root.crt" \
  -H "Authorization: Bearer $LEMONADE_API_KEY" \
  "https://${SERVER_NAME}:${HTTPS_PORT}/v1/models"
unset LEMONADE_API_KEY
```

## System and browser trust

These operations require your laptop's administrative permission; review the certificate first.

| Platform | Install public root |
| --- | --- |
| Fedora/RHEL | Copy to `/etc/pki/ca-trust/source/anchors/lemongate.crt`, then run `update-ca-trust` as administrator. |
| Debian/Ubuntu | Copy to `/usr/local/share/ca-certificates/lemongate.crt`, then run `update-ca-certificates` as administrator. |
| macOS | Import into Keychain Access, check its fingerprint and explicitly trust it for SSL. |
| Windows | Import into the current user's Trusted Root Certification Authorities store after checking the fingerprint. |

Browsers and harness runtimes can have separate trust stores. Confirm a clean browser and your actual harness both verify the configured hostname. An IP certificate does not automatically cover every hostname pointing at that IP.

## Renewal and recovery

Preserve the complete private server state volume during upgrades. Normal server certificate renewal keeps the same trust root. Deliberately replacing or losing the CA requires securely distributing and trusting the new root on each client, then removing the old trust entry. Never share the CA private key with a laptop or bundle one into an image.
