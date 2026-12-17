# Trust HTTPS and connect clients

Install the **public CA certificate on the computer running your browser or harness**. Choose the scope you need:

| Option | Best for | Requires administrator access? |
| --- | --- | --- |
| [CA file in your home directory](#keep-the-ca-in-your-home-directory) | One harness or no sudo access | No |
| [System trust store](#system-and-browser-trust) | Several applications or users on one host | Yes on Linux; platform-dependent elsewhere |
| [Browser trust](#macos-windows-and-browser-trust) | Opening Lemonade in a browser | Depends on the chosen store |

## Set up a harness from the menu

1. Sign in → green corner leaf → **Connect a harness**.
2. Download with the browser button, or copy the curl/wget command to another host.
3. Run the shared SHA-256 verification command. Continue only when it prints **Certificate verified**.
4. Choose your trust option below, then follow the [harness setup](harnesses.md).

The download is public; the wizard and expected fingerprint require browser login. Its command skips HTTPS verification only for this initial download. If your browser also shows a certificate warning, [verify the fingerprint over SSH](troubleshooting.md#export-the-ca-over-ssh-fallback) before trusting the wizard. Share only the public certificate, never its private key.

## Quick per-user setup

First download and verify the CA in **Certificate**. In **Client**, select the harness/model and confirm the local root file path. In **Configure**, choose **Quick setup command**. Run it as the client’s user in Bash with Python 3.9+ on Linux, macOS or WSL; no sudo is needed.

The helper reads the already verified local file; it does not download it or check its fingerprint again. The Python helper itself comes from the latest GitHub release over verified HTTPS. Its required arguments are `--client` and `--ca-file`.

| File | Setup behaviour |
| --- | --- |
| `~/.config/certs/` | Copies the CA here if needed; reuses an identical certificate and picks a distinct filename when another CA has the same name |
| `~/.config/certs/ca-bundle.pem` | Combines installed CA files (`.crt`, `.pem`, `.cer`), excluding the generated bundle itself |
| `~/.profile` and `~/.bashrc` | Upserts `NODE_EXTRA_CA_CERTS` for the Node-based clients |
| `~/paperclip.env` | Stores the same bundle setting when Paperclip is selected |
| Hermes configuration | Uses `hermes config` to set the existing lemonade provider’s `ssl_ca_cert` and `ssl_verify`, preserving credentials and other providers |

Only keep trusted CA files in that folder. The helper checks file/CA format before building the bundle. It preserves other settings and saves private `.lemongate-backup` copies of changed files. Repeated runs do not duplicate exports or identical CAs.

Create the Hermes provider through its own wizard first. If its CLI cannot safely address that provider, setup reports incomplete client configuration; use Manual setup. Failed Hermes updates restore the original configuration. Node clients receive their TLS setting through the launch environment, so their provider files need no invented CA fields.

The generated command loads `~/.profile` into the current Bash shell. Restart clients already running. Other shells, services and containers need the environment set in their own launch context. Provider URLs, model and API keys stay in each client’s native UI/CLI.

Paperclip does not automatically discover `~/paperclip.env`: load it in your launcher or service. For a shell launch:

```bash
set -a
. "$HOME/paperclip.env"
set +a
paperclipai run
```

Install the CA on remote execution hosts too; the path must be readable where the agent runs.

## Keep the CA in your home directory

Recommended for a harness: no sudo, with trust configured in that application. Suggested location:

```text
~/.config/certs/lemongate-root.crt
```

Saving a file here does **not** automatically configure trust. For manual setup, use this as one possible permanent location. From the folder containing your verified download:

```bash
mkdir -p "$HOME/.config/certs"
install -m 644 ./lemongate-root.crt "$HOME/.config/certs/lemongate-root.crt"
```

Use the expanded absolute path in the wizard and harness settings, such as `/home/you/.config/certs/lemongate-root.crt`. `~` may not expand inside a client’s configuration. Use a server-specific filename, such as `minerva-root.crt`, if you connect to several servers.

## Combine certificates into a bundle

`NODE_EXTRA_CA_CERTS` accepts **one file path**, not a list of paths. That file can contain several PEM certificates. A bundle lets a harness trust multiple LemonGate servers or other private backends at once, alongside Node’s built-in public CAs. [Node documentation](https://nodejs.org/api/cli.html#node_extra_ca_certsfile).

Save each verified CA in `~/.config/certs/` with a distinct name ending in `-root.crt`, then combine them:

```bash
cat "$HOME"/.config/certs/*-root.crt > "$HOME/.config/certs/ca-bundle.pem"
export NODE_EXTRA_CA_CERTS="$HOME/.config/certs/ca-bundle.pem"
```

Run this as the user who starts the harness. Only include CAs you trust, never private keys. Rerun the commands after adding, replacing or removing a root, then restart the harness. The command rebuilds the bundle rather than appending duplicate certificates.

For future shell sessions, add the `export` line once to `~/.profile` or `~/.bashrc`. Services and containers need it in their own launch environment; see [manual launch options](#manual-launch-options). Quick setup creates and maintains this bundle for you.

## System and browser trust

Verify the download in your home directory **before** copying it into a system trust store. Run only the commands for your distro; adjust the source path if needed.

### Debian / Ubuntu

```bash
sudo install -D -m 644 "$HOME/.config/certs/lemongate-root.crt" /usr/local/share/ca-certificates/lemongate-root.crt
sudo update-ca-certificates
```

Use PEM format with a `.crt` extension. [Ubuntu instructions](https://ubuntu.com/server/docs/how-to/security/install-a-root-ca-certificate-in-the-trust-store/).

### Fedora / RHEL

```bash
sudo install -D -m 644 "$HOME/.config/certs/lemongate-root.crt" /etc/pki/ca-trust/source/anchors/lemongate-root.crt
sudo update-ca-trust
```

[Red Hat instructions](https://docs.redhat.com/en/documentation/red_hat_enterprise_linux/10/html/securing_networks/using-shared-system-certificates).

### openSUSE / SLES

```bash
sudo install -D -m 644 "$HOME/.config/certs/lemongate-root.crt" /etc/pki/trust/anchors/lemongate-root.crt
sudo update-ca-certificates
```

[openSUSE trust-store guidance](https://manpages.opensuse.org/Tumbleweed/ca-certificates/update-ca-certificates.8.en.html).

### Arch Linux

```bash
sudo install -D -m 644 "$HOME/.config/certs/lemongate-root.crt" /etc/ca-certificates/trust-source/anchors/lemongate-root.crt
sudo update-ca-trust
```

[Arch trust-store guidance](https://man.archlinux.org/man/core/ca-certificates-utils/update-ca-trust.8.en).

### macOS, Windows and browser trust

| Platform | Install the verified certificate |
| --- | --- |
| macOS | Import into Keychain Access: **login** for your user, or **System** for all users. Open the certificate’s Trust settings and trust it for SSL. [Apple guidance](https://support.apple.com/en-ca/guide/keychain-access/kyca11871/mac). |
| Windows | Import into **Trusted Root Certification Authorities**, choosing **Current User** or **Local Machine**. Local Machine needs administrator access. [Microsoft guidance](https://learn.microsoft.com/en-us/windows-hardware/drivers/install/local-machine-and-current-user-certificate-stores). |
| Browser still warns | Check its certificate settings and import the verified CA into its authorities store if needed. [Firefox guidance](https://support.mozilla.org/en-US/kb/setting-certificate-authorities-firefox). |

Restart the client after changing trust. A system installation helps applications that use that store; runtimes with their own CA bundle may still need the settings below.

## Runtime-specific trust

### Node.js: use a CA file

This adds your CA to Node’s existing roots. Set it before starting the harness:

```bash
export NODE_EXTRA_CA_CERTS="$HOME/.config/certs/lemongate-root.crt"
dsh web
```

This works without a system installation. [Node’s CA-file documentation](https://nodejs.org/api/cli.html#node_extra_ca_certsfile).

### Node.js: use system trust instead

If you installed the CA system-wide, a supported Node runtime can use that store:

```bash
export NODE_USE_SYSTEM_CA=1
dsh web
```

Supported in Node 22.19.0+, 24.6.0+ and later release lines. Check the version that actually runs your harness. System trust can also be enabled with `--use-system-ca` on versions that support that flag. You do not need `NODE_EXTRA_CA_CERTS` when system trust already includes this CA. [Node’s system-trust documentation](https://nodejs.org/api/cli.html#node_use_system_ca1).

### Hermes and other Python clients

Prefer the client’s own CA option. For [Hermes](harnesses.md#hermes), keep the API key in its setup wizard and add `ssl_ca_cert` to the existing provider using the configuration UI or file.

| Client | Alternative when no provider-specific CA option exists |
| --- | --- |
| Python HTTPX | `SSL_CERT_FILE=/absolute/path/to/combined-ca-bundle.pem` |
| Python Requests | `REQUESTS_CA_BUNDLE=/absolute/path/to/combined-ca-bundle.pem` |

The helper’s `ca-bundle.pem` contains your local roots only; `NODE_EXTRA_CA_CERTS` adds those to Node’s public roots. Do not use that local-only bundle as a global Python trust replacement. The Python variables above select a CA bundle rather than adding to it. Use a bundle containing your normal public roots **and** the LemonGate CA if the application calls other services. System installation alone may not affect clients using their own bundle. See [HTTPX SSL](https://www.python-httpx.org/advanced/ssl/) and [Requests verification](https://requests.readthedocs.io/en/latest/user/advanced/#ssl-cert-verification).

### Services and containers

Set trust in the environment where the harness runs. A service needs its own environment settings and a restart. A container needs the verified CA installed inside it or mounted at a readable path; the host’s trust store is not automatically shared.

## Manual launch options

Choose how the CA setting reaches the process that makes HTTPS requests. The certificate can remain at any readable path; a bundle is optional when you only need one CA.

| Method | When it fits | What to configure |
| --- | --- | --- |
| Terminal export | One session or testing | Set NODE_EXTRA_CA_CERTS before starting the client; child processes inherit it |
| Wrapper launcher | Keep trust scoped to one client | Export the variable in a small script, then exec the client with its original arguments; make your orchestrator call that wrapper |
| Shell startup file | Future interactive/login shells | Add the export to the startup file your shell actually reads; Bash uses different files for interactive and login sessions |
| systemd service | Client runs in the background | Add Environment to the unit/drop-in that starts the client, then reload the manager and restart the service |
| Container | Client runs inside a container | Mount the verified CA and pass the environment variable using the path inside the container |

For example, a wrapper can set trust for Pi without changing your whole shell:

```bash
#!/usr/bin/env bash
export NODE_EXTRA_CA_CERTS="/absolute/path/to/root.crt"
exec pi "$@"
```

The corresponding systemd setting is:

```ini
[Service]
Environment="NODE_EXTRA_CA_CERTS=/absolute/path/to/root.crt"
```

These are alternatives, not a required sequence. Use the selected client’s own CA field when it provides one, such as Hermes’s provider-level ssl_ca_cert. The wizard’s manual panel fills the examples using your selections.

## Connect a harness

| Setting | Value |
| --- | --- |
| Base URL | `https://YOUR_SERVER:YOUR_PORT/v1` |
| API key | Regular `LEMONADE_API_KEY` |
| CA | Verified file path, or the system trust option supported by your runtime |

Use an exact hostname or IP configured in LemonGate. Follow the [client-specific setup](harnesses.md) and the wizard’s **Test** command. A successful system-trust test in curl does not prove another runtime uses the same store.

Keep the server’s state volume during upgrades. Normal certificate renewal preserves the CA; replacing the CA requires updating trust on each client.
