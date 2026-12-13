# Security model

LemonGate protects remote access, not a compromised server or an attacker who already holds your credentials. Keep native Lemonade and backend listeners on loopback. Use a regular Lemonade API key plus a different server-only admin key.

- `/ping` and `/ping/` intentionally expose only a constant HTTPS reachability response without login (GET/HEAD). They do not contact native Lemonade; all UI/API permissions below remain enforced.
- Harness keys are forwarded unchanged for Lemonade to validate. An exact method/path policy limits them to inference and discovery; unknown routes and explicit management remain browser-only.
- Unknown/expired keys must pass anonymous discovery (`401`), then authenticated discovery (`200`). Up to 1,024 SHA-256 fingerprints stay in memory. Successful responses renew a 30-minute idle timeout; three hours forces revalidation. Native `401` evicts the key, detected open authentication clears all keys, and restart clears the cache.
- The leaf-menu API Console uses the same browser administrator permissions as native management. Requests stay on native API paths at the current origin, without adding API-key headers or following redirects. Responses are bounded and rendered as text/audio/downloads; HTML is never executed. It does not test a harness key's narrower permissions or store request history.
- AuthCrunch authenticates browser administrators. Its access JWT and persistent browser cookie last twelve hours from sign-in; inactivity does not shorten that window. Independent browsers have separate logins. Logout clears your browser cookie; a copied JWT can still work until expiry. Existing WebSockets are not revoked by deleting that cookie. Close administration tabs/connections when ending a session.
- Interactive setup keeps the native admin key in a private state file and the browser password as a bcrypt hash. Reruns require the service to be stopped and preserve its identity/CA; protect the volume as carefully as any credential store.
- Only the public CA certificate is downloadable. Initial trust needs a trusted transfer or independent fingerprint check. Keep the private state volume and backups protected: they contain CA and signing keys.
- The generated configuration bounds login request sizes, permits only the required login surface and removes inherited forward-proxy settings. AuthCrunch's optional profile, operator and documents applications are deliberately unavailable.
- Only configured HTTPS authorities are served. Each alias keeps its own browser origin and host-only cookies; alias-to-alias unsafe requests are rejected. Discovery snapshots the hostname and optional default-interface IPv4 at setup, while explicit aliases can override that choice. Changing addresses requires stopped-state reconfiguration.
- Only operator-configured loopback upstreams are supported. Do not replace the upstream with an untrusted service or remove the generated route/media guards.

The release pins AuthCrunch 1.7.0 and includes its dependency notices. A clean malware scan is not a security guarantee; some upstream advisories are addressed through the restricted feature set and request boundaries rather than dependency updates. Changes to identity providers, exposed portal applications, tracing or upstream trust need a fresh assessment.

Local login, native-key separation, CA trust/export and transport behaviour have automated tests. Real GitLab/OIDC configuration, hardware inference and model/backend installation still need qualification on the first Lemonade deployment.

API clients can read model discovery and inference statistics with their native regular key through `/v1/` or `/api/v1/`. LemonGate forwards that key unchanged; it never upgrades a machine request to its server-held administrator credential. Model management and server configuration still require a browser session.

If native API authentication is disabled, previously verified keys can continue working until expiry/revalidation; unknown keys remain blocked. Keep native authentication enabled.
