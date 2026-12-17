# Connect a harness

Open the green corner leaf → **Connect a harness** after signing in.

1. **Certificate:** download the root to any readable location on the client host and verify its SHA-256.
2. **Client:** choose your harness and model. The root certificate path is filled from step 1; change it if needed.
3. **Configure:** choose quick setup or the manual guidance below.
4. **Test:** check HTTPS and model discovery.

[Verify a browser certificate warning](troubleshooting.md#export-the-ca-over-ssh-fallback) before trusting the wizard.

## Quick setup

In **Configure**, run the quick setup command in Bash on your harness computer. Requires Python 3.9+; no sudo needed. Restart your client afterwards.

Set the endpoint, model and regular API key through your client’s own setup. For Hermes, add a provider named **lemonade** with `hermes model` before running quick setup. Use the manual guidance below for client-specific connection settings, services or containers.

## Manual setup: understand the settings

HTTPS needs a trusted CA as well as the regular Lemonade API key. The CA proves the server’s identity; it does not replace the API key. Use these connection values:

| Setting | Value |
| --- | --- |
| Provider name | lemonade |
| OpenAI-compatible URL | https://YOUR_SERVER:YOUR_PORT/v1 |
| Model | Exact Lemonade model ID or alias |
| Credential | Regular LEMONADE_API_KEY |

### How the client receives the CA

For Node-based clients, NODE_EXTRA_CA_CERTS adds your root file or bundle to the normal public roots. It must be set before the client process starts. You can provide it in a terminal, a wrapper launcher, shell startup files or the service/container environment. Choose the scope that fits how you run the client; see [manual launch options](trust.md#manual-launch-options).

Hermes instead exposes a provider-specific ssl_ca_cert setting. Keep ssl_verify enabled and its existing stored-key reference. Other runtimes may use a system trust store or their own CA bundle; [compare trust options](trust.md).

The examples below explain each client’s connection settings. Treat commands as examples, merge configuration instead of replacing whole files, and use the native UI/CLI where available. Supply referenced API-key variables through your credential manager or a private environment file. Replace example model limits with the limits your backend supports.

## OpenCode

Install the plugin once using the command below. It reads the saved host and regular API key and discovers Lemonade models. Then select lemonade and your model in OpenCode; no new provider block is needed. Update or remove any existing lemonade provider block: the plugin preserves it, including its old endpoint and credentials. Keep your CA and regular key in the launch environment.

```bash
opencode plugin add opencode-lemonade
```

**In OpenCode: select the lemonade provider and model**:

```text
Provider: lemonade
Model: MODEL_NAME
Server: https://YOUR_SERVER:YOUR_PORT/v1
```

Example start command, after configuring trust and credentials:

```bash
opencode --standalone
```

[Reference 1](https://github.com/abn/opencode-lemonade/blob/main/README.md) · [Reference 2](https://opencode.ai/docs/network).

## Hermes

Run the Hermes setup wizard (hermes model), add a Custom endpoint named lemonade using this server’s /v1 URL, and enter your regular Lemonade API key and model there. Hermes stores the key separately and keeps its reference in the configuration. Keep that reference. Then use the web UI configuration editor or ~/.hermes/config.yaml to add only the TLS fields below to the existing provider. Do not replace the entry or create a duplicate.

```bash
hermes model
```

**Add these TLS fields to the lemonade entry in custom_providers**:

```yaml
# Endpoint to enter in the wizard: https://YOUR_SERVER:YOUR_PORT/v1
# Model to select: "MODEL_NAME"
# Add inside the existing lemonade provider entry:
ssl_ca_cert: "/ABSOLUTE/PATH/lemongate-root.crt"
ssl_verify: true
```

Example start command, after configuring trust and credentials:

```bash
hermes
```

[Reference 1](https://github.com/NousResearch/hermes-agent/blob/main/hermes_cli/config.py) · [Reference 2](https://hermesagent.com/docs/user-guide/configuration).

## DeepSeek Harness (DSH)

Start DSH with the CA setting below. In its web UI, open Settings → Models and add a custom OpenAI-compatible provider named lemonade. Enter the connection details below and your regular Lemonade API key there, then select the model. No provider file edits or API-key environment variables are needed.

```bash
dsh web
```

**In DSH: Settings → Models**:

```text
Provider name: lemonade
Base URL: https://YOUR_SERVER:YOUR_PORT/v1
API: OpenAI-compatible (chat completions)
Model ID: MODEL_NAME
API key: your regular Lemonade API key
```
[Reference 1](https://github.com/deepseek-ai/deepseek-harness/blob/master/docs/user/guide/providers.md) · [Reference 2](https://nodejs.org/api/cli.html#node_extra_ca_certsfile).

## Pi

Lemonade has an official Pi integration. For remote HTTPS, configure this provider on the harness computer, start Pi with the CA environment, then choose lemonade and your model in /model.

**Merge into ~/.pi/agent/models.json**:

```json
{
  "providers": {
    "lemonade": {
      "baseUrl": "https://YOUR_SERVER:YOUR_PORT/v1",
      "api": "openai-completions",
      "apiKey": "${LEMONADE_API_KEY}",
      "compat": {
        "supportsStore": false,
        "maxTokensField": "max_tokens"
      },
      "models": [
        {
          "id": "MODEL_NAME",
          "contextWindow": 32768,
          "maxTokens": 4096
        }
      ]
    }
  }
}
```

Example start command, after configuring trust and credentials:

```bash
pi
```

[Reference 1](https://github.com/lemonade-sdk/lemonade/blob/main/docs/integrations/pi.md) · [Reference 2](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md) · [Reference 3](https://nodejs.org/api/cli.html#node_extra_ca_certsfile).

## OpenClaw

Run the wizard with the CA setting below. Choose Custom Provider (under More… if shown), enter these details and your regular Lemonade API key, then save. Let OpenClaw manage the provider and credentials. If you use its background service, give that service the CA environment setting and restart it; a terminal export may not reach the service.

```bash
openclaw onboard
```

**In the onboarding wizard: Custom Provider**:

```text
Provider name: lemonade
Base URL: https://YOUR_SERVER:YOUR_PORT/v1
Compatibility: OpenAI-compatible (chat completions)
Model ID: MODEL_NAME
API key: your regular Lemonade API key
```

Example start command, after configuring trust and credentials:

```bash
openclaw gateway run
```

[Reference 1](https://docs.openclaw.ai/start/wizard) · [Reference 2](https://docs.openclaw.ai/help/environment) · [Reference 3](https://nodejs.org/api/cli.html#node_extra_ca_certsfile).

## Paperclip

An environment file is one way to pass TLS settings into the Paperclip process; make sure its launcher actually loads that file. Configure the Lemonade URL, model and regular API key in Paperclip’s agent/provider settings. For a remote or containerised agent, the CA file must exist on its execution host too.

**Environment setting in ~/paperclip.env**:

```text
# Lemonade URL for the agent: https://YOUR_SERVER:YOUR_PORT/v1
# Model: "MODEL_NAME"
NODE_EXTRA_CA_CERTS='/ABSOLUTE/PATH/lemongate-root.crt'
```

Example start command, after configuring trust and credentials:

```bash
set -a
. "$HOME/paperclip.env"
set +a
paperclipai run
```

[Reference 1](https://github.com/paperclipai/paperclip-docs/blob/main/docs/reference/adapters/pi.md) · [Reference 2](https://github.com/paperclipai/paperclip-docs/blob/main/docs/reference/deploy/environment-variables.md).

## Check the connection

Run the model-list command in the dialog’s **Test** stage. Model-list JSON means HTTPS and the regular key work. A 401 means check the key; a certificate error means check the CA path and saved HTTPS address.

For browser/system trust, see [Trust HTTPS](trust.md). These recipes were checked against upstream sources on 14 December 2026; client versions and model capabilities vary. No reliable Lemonade-specific popularity ranking is available.
