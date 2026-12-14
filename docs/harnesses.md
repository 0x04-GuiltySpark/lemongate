# Connect a harness

Open the green corner leaf → **Connect a harness** after signing in. The dialog downloads the CA, shows its fingerprint and generates settings for your current HTTPS address. Choose your harness, enter the CA file’s permanent absolute path and your model ID or alias.

## Before you start

1. Save the CA on the computer running the harness. [Verify a certificate warning if needed](troubleshooting.md#export-the-ca-over-ssh-fallback) before trusting it.
2. Use **LEMONADE_API_KEY**, not the admin key or browser password.
3. Merge the example into your existing configuration. Set model context/output limits to the values your backend supports.
4. Restart the client after changing CA settings. For a background service, set the variables in that service’s environment too.

Your harness → **HTTPS + regular API key** → LemonGate → **loopback** → Lemonade

The recipes below cover Hermes, OpenCode, DSH, Pi and OpenClaw. Pi has an official Lemonade guide, DSH has a community Lemonade integration, and AMD publishes an OpenClaw/Lemonade playbook. Hermes and OpenCode document OpenAI-compatible provider configuration. There is no reliable Lemonade-specific usage ranking; these are selected integrations, not a “top five” claim. Reviewed against upstream documentation on 14 December 2026; individual client/model combinations are not certified here.

## Set the key in your terminal

Use a Bash terminal on Linux, macOS or WSL. On macOS, run `bash` first.

```bash
read -rs -p 'Regular Lemonade API key: ' LEMONADE_API_KEY; echo
export LEMONADE_API_KEY
```

Replace the URL, model and absolute CA path in each example. The in-app dialog fills in your current URL automatically.

## OpenCode

Run `opencode --version`. For v1, select **v1** in the dialog to generate its `provider/npm/options` format; the example below is v2. Set CA trust before launching the process; the background service needs its own environment.

**Merge into opencode.jsonc (OpenCode v2)**:

```json
{
  "providers": {
    "lemongate": {
      "name": "LemonGate",
      "env": [
        "LEMONADE_API_KEY"
      ],
      "package": "@opencode/ai/providers/openai-compatible",
      "settings": {
        "baseURL": "https://YOUR_SERVER:YOUR_PORT/v1"
      },
      "models": {
        "MODEL_NAME": {
          "name": "MODEL_NAME"
        }
      }
    }
  },
  "model": "lemongate/MODEL_NAME"
}
```

Start from the terminal where you exported the key:

```bash
export NODE_EXTRA_CA_CERTS='/ABSOLUTE/PATH/lemongate-root.crt'
opencode --standalone
# Background service instead:
# opencode service set env NODE_EXTRA_CA_CERTS '/ABSOLUTE/PATH/lemongate-root.crt'
# opencode service start
```

[Reference 1](https://opencode.ai/docs/providers) · [Reference 2](https://opencode.ai/docs/network).

## Hermes

Use the named provider below, then restart Hermes. ssl_ca_cert applies to this provider without replacing trust for unrelated services.

**Merge into ~/.hermes/config.yaml**:

```yaml
providers:
  lemongate:
    api: "https://YOUR_SERVER:YOUR_PORT/v1"
    key_env: LEMONADE_API_KEY
    transport: chat_completions
    ssl_ca_cert: "/ABSOLUTE/PATH/lemongate-root.crt"
    ssl_verify: true
model:
  provider: custom:lemongate
  default: "MODEL_NAME"
```

Start from the terminal where you exported the key:

```bash
hermes
```

[Reference 1](https://hermesagent.com/docs/integrations/providers).

## DeepSeek Harness (DSH)

Use the built-in pi-ai adapter for OpenAI-compatible endpoints. Select the lemongate provider and model in DSH. If your profile does not mount this adapter, follow its official configuration guide first.

**Merge into the pi-ai adapter row in your profile’s cordis.patch.yml**:

```yaml
- name: '@deepseek-ai/dsh-llm-pi-ai'
  config:
    providers:
      lemongate:
        apiKeyEnv: LEMONADE_API_KEY
        api: openai-completions
        baseURL: "https://YOUR_SERVER:YOUR_PORT/v1"
        models:
          - id: "MODEL_NAME"
            contextWindow: 32768
```

Start from the terminal where you exported the key:

```bash
export NODE_EXTRA_CA_CERTS='/ABSOLUTE/PATH/lemongate-root.crt'
dsh web
```

[Reference 1](https://github.com/deepseek-ai/deepseek-harness/blob/master/packages/llm/llm-pi-ai/README.md) · [Reference 2](https://github.com/ziouf/dsh-lemonade-provider) · [Reference 3](https://nodejs.org/api/cli.html#node_extra_ca_certsfile).

## Pi

Lemonade has an official Pi integration. For remote HTTPS, configure this provider on the harness computer, start Pi with the CA environment, then choose lemongate and your model in /model.

**Merge into ~/.pi/agent/models.json**:

```json
{
  "providers": {
    "lemongate": {
      "baseUrl": "https://YOUR_SERVER:YOUR_PORT/v1",
      "api": "openai-completions",
      "apiKey": "${LEMONADE_API_KEY}",
      "models": [
        {
          "id": "MODEL_NAME"
        }
      ]
    }
  }
}
```

Start from the terminal where you exported the key:

```bash
export NODE_EXTRA_CA_CERTS='/ABSOLUTE/PATH/lemongate-root.crt'
pi
```

[Reference 1](https://github.com/lemonade-sdk/lemonade/blob/main/docs/integrations/pi.md) · [Reference 2](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md) · [Reference 3](https://nodejs.org/api/cli.html#node_extra_ca_certsfile).

## OpenClaw

Set contextWindow and maxTokens to your model’s actual limits. Start the gateway with the CA and key in its environment; a managed service needs those settings in its service environment too, followed by a restart.

**Merge into ~/.openclaw/openclaw.json**:

```json
{
  "models": {
    "providers": {
      "lemongate": {
        "baseUrl": "https://YOUR_SERVER:YOUR_PORT/v1",
        "apiKey": "${LEMONADE_API_KEY}",
        "api": "openai-completions",
        "models": [
          {
            "id": "MODEL_NAME",
            "name": "MODEL_NAME",
            "contextWindow": 32768,
            "maxTokens": 4096
          }
        ]
      }
    }
  },
  "agents": {
    "defaults": {
      "model": {
        "primary": "lemongate/MODEL_NAME"
      }
    }
  }
}
```

Start from the terminal where you exported the key:

```bash
export NODE_EXTRA_CA_CERTS='/ABSOLUTE/PATH/lemongate-root.crt'
openclaw gateway run
```

[Reference 1](https://developer.amd.com/playbooks/openclaw-lemonade-server/) · [Reference 2](https://docs.openclaw.ai/providers/vllm) · [Reference 3](https://docs.openclaw.ai/help/environment).

## Check before starting the harness

Use the dialog’s CA-verified model-list command. JSON means TLS and API-key access work; 401 means the regular key needs checking. A certificate error means the CA path or saved HTTPS address needs checking. Keep TLS verification enabled.

For system/browser trust, see [Trust HTTPS](trust.md). Local model tool support and API compatibility still depend on Lemonade and the selected backend.
