# HTTPS, login and API keys

Lemonade already checks API keys. LemonGate adds HTTPS for LAN access and a browser login so you do not have to enter the admin API key in the Web UI.

![Browser password and regular API-key requests reach LemonGate over HTTPS. On the same Linux server, LemonGate forwards browser administration with the admin key and API requests with the client's regular key to Lemonade over loopback.](diagrams/access.svg)

## Who checks what?

| Connection | LemonGate | Lemonade |
| --- | --- | --- |
| Browser | Checks the login password and keeps the admin API key on the server. | Validates the admin key for Web UI/API actions. |
| API client | Provides HTTPS and forwards the regular key unchanged. | Validates the regular API key. |
| Certificate | Creates and renews HTTPS certificates using a local CA. | Stays on the server's loopback connection. |

## What to keep private

- Set **both** Lemonade API keys, with different values. Give clients only the regular key.
- Keep the state volume and backups private: they contain the admin key, password hash and certificate/signing keys.
- Share only the **public CA certificate**. [Trust it on each client](trust.md) over a trusted connection.
- Keep native Lemonade and backend ports off the LAN. Expose only LemonGate's configured HTTPS port.

## Access and sessions

API clients can run inference and read model lists, statistics and metrics. Explicit model management, server settings and the [API Console](api-console.md) use the browser's administrator session.

Browser sessions last **12 hours from sign-in**. Different browsers can stay signed in separately. Logout affects the current browser; copied tokens and existing connections may remain valid until expiry. Close administration tabs when finished.

`/ping/` is public and returns only a fixed reachability response. It does not grant API or Web UI access.
