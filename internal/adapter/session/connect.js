const dialogs = new WeakMap();
const docs = 'https://streaming-tech.github.io/lemongate/docs/';

// Provider examples follow the linked upstream documentation. Values are text,
// never executable markup; credentials are entered only in the client's shell.
export function harnessGuides(origin, model, caPath = '/ABSOLUTE/PATH/lemongate-root.crt', openCodeVersion = 'v2') {
  const q = JSON.stringify;
  const sh = value => "'" + value.replaceAll("'", "'\"'\"'") + "'";
  const base = origin + '/v1';
  const guides = [
    { id: 'opencode', name: 'OpenCode', file: 'Merge into opencode.jsonc (OpenCode v2)', note: 'For v1, follow the versioned provider guide. Set CA trust before launching the process; the background service needs its own environment.',
      config: JSON.stringify({ providers: { lemongate: { name: 'LemonGate', env: ['LEMONADE_API_KEY'], package: '@opencode/ai/providers/openai-compatible', settings: { baseURL: base }, models: { [model]: { name: model } } } }, model: 'lemongate/' + model }, null, 2),
      launch: `export NODE_EXTRA_CA_CERTS=${sh(caPath)}\nopencode --standalone\n# Background service instead:\n# opencode service set env NODE_EXTRA_CA_CERTS ${sh(caPath)}\n# opencode service start`,
      sources: ['https://opencode.ai/docs/providers', 'https://opencode.ai/docs/network'] },
    { id: 'hermes', name: 'Hermes', file: 'Merge into ~/.hermes/config.yaml', note: 'Use the named provider below, then restart Hermes. ssl_ca_cert applies to this provider without replacing trust for unrelated services.',
      config: `providers:\n  lemongate:\n    api: ${q(base)}\n    key_env: LEMONADE_API_KEY\n    transport: chat_completions\n    ssl_ca_cert: ${q(caPath)}\n    ssl_verify: true\nmodel:\n  provider: custom:lemongate\n  default: ${q(model)}`,
      launch: 'hermes', sources: ['https://hermesagent.com/docs/integrations/providers'] },
    { id: 'dsh', name: 'DeepSeek Harness (DSH)', file: "Merge into the pi-ai adapter row in your profile’s cordis.patch.yml", note: 'Use the built-in pi-ai adapter for OpenAI-compatible endpoints. Select the lemongate provider and model in DSH. If your profile does not mount this adapter, follow its official configuration guide first.',
      config: `- name: '@deepseek-ai/dsh-llm-pi-ai'\n  config:\n    providers:\n      lemongate:\n        apiKeyEnv: LEMONADE_API_KEY\n        api: openai-completions\n        baseURL: ${q(base)}\n        models:\n          - id: ${q(model)}\n            contextWindow: 32768`,
      launch: `export NODE_EXTRA_CA_CERTS=${sh(caPath)}\ndsh web`, sources: ['https://github.com/deepseek-ai/deepseek-harness/blob/master/packages/llm/llm-pi-ai/README.md', 'https://github.com/ziouf/dsh-lemonade-provider', 'https://nodejs.org/api/cli.html#node_extra_ca_certsfile'] },
    { id: 'pi', name: 'Pi', file: 'Merge into ~/.pi/agent/models.json', note: 'Lemonade has an official Pi integration. For remote HTTPS, configure this provider on the harness computer, start Pi with the CA environment, then choose lemongate and your model in /model.',
      config: JSON.stringify({ providers: { lemongate: { baseUrl: base, api: 'openai-completions', apiKey: '${LEMONADE_API_KEY}', models: [{ id: model }] } } }, null, 2),
      launch: `export NODE_EXTRA_CA_CERTS=${sh(caPath)}\npi`, sources: ['https://github.com/lemonade-sdk/lemonade/blob/main/docs/integrations/pi.md', 'https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md', 'https://nodejs.org/api/cli.html#node_extra_ca_certsfile'] },
    { id: 'openclaw', name: 'OpenClaw', file: 'Merge into ~/.openclaw/openclaw.json', note: 'Set contextWindow and maxTokens to your model’s actual limits. Start the gateway with the CA and key in its environment; a managed service needs those settings in its service environment too, followed by a restart.',
      config: JSON.stringify({ models: { providers: { lemongate: { baseUrl: base, apiKey: '${LEMONADE_API_KEY}', api: 'openai-completions', models: [{ id: model, name: model, contextWindow: 32768, maxTokens: 4096 }] } } }, agents: { defaults: { model: { primary: 'lemongate/' + model } } } }, null, 2),
      launch: `export NODE_EXTRA_CA_CERTS=${sh(caPath)}\nopenclaw gateway run`, sources: ['https://developer.amd.com/playbooks/openclaw-lemonade-server/', 'https://docs.openclaw.ai/providers/vllm', 'https://docs.openclaw.ai/help/environment'] },
  ];
  if (openCodeVersion === 'v1') Object.assign(guides[0], {
    file: 'Merge into opencode.json (OpenCode v1)',
    note: 'Run opencode --version to check your version. This v1 recipe uses provider/npm/options; v2 uses providers/package/settings. Restart OpenCode after setting its CA file.',
    config: JSON.stringify({ provider: { lemongate: { name: 'LemonGate', npm: '@ai-sdk/openai-compatible', options: { baseURL: base, apiKey: '{env:LEMONADE_API_KEY}' }, models: { [model]: { name: model } } } }, model: 'lemongate/' + model }, null, 2),
    launch: `export NODE_EXTRA_CA_CERTS=${sh(caPath)}\nopencode`,
    sources: ['https://opencode.ai/v1/docs/providers/', 'https://opencode.ai/v1/docs/network/'],
  });
  return guides;
}

export function openConnection(root, returnFocus) {
  let dialog = dialogs.get(root);
  if (dialog) { if (!dialog.open) dialog.showModal(); return; }
  dialog = document.createElement('dialog');
  dialog.className = 'api-console connection-guide';
  dialog.setAttribute('aria-labelledby', 'connection-title');
  dialog.innerHTML = `
    <header class="console-header"><div><h2 id="connection-title">Connect a harness</h2><p>Download the CA, configure your client, then test HTTPS.</p></div><button type="button" class="console-close" aria-label="Close connection guide">×</button></header>
    <div class="connection-workspace">
    <section class="connection-steps">
      <div class="connection-flow" role="img" aria-label="Your harness connects over HTTPS to LemonGate, which forwards locally to Lemonade"><span>Your harness</span><b>HTTPS →</b><span>LemonGate</span><b>local →</b><span>Lemonade</span></div>
      <h3>1. Download and keep the CA</h3>
      <p>Save this public certificate on the computer running your harness. It grants no API access.</p>
      <a class="connection-download" href="/_lemongate/ca.crt" download="lemongate-root.crt">Download CA certificate</a>
      <p class="connection-status" role="status">Loading certificate fingerprint…</p>
      <details><summary>First connection or certificate warning?</summary><p>Compare this fingerprint with the server over a trusted channel before installing the CA. A download through an unverified connection cannot establish its own identity.</p><a href="${docs}troubleshooting/#export-the-ca-over-ssh-fallback" target="_blank" rel="noopener noreferrer">Optional SSH verification/export</a></details>
      <p>Keep the file at a permanent path. The examples use the absolute path you enter below.</p>
      <label>CA file path on your harness computer<input name="ca-path" value="/ABSOLUTE/PATH/lemongate-root.crt" maxlength="1024" spellcheck="false"></label>
      <h3>2. Choose your harness</h3>
      <label>Harness<select name="harness"></select></label>
      <label class="connection-opencode-version">OpenCode version<select name="opencode-version"><option value="v2">v2</option><option value="v1">v1</option></select></label>
      <label>Lemonade model ID or alias<input name="model" value="MODEL_NAME" maxlength="256" spellcheck="false"></label>
      <p>Use a downloaded model’s exact ID, or an alias configured in the API Console. Use your model’s actual context limits where an example shows 32768. Examples use Bash on Linux, macOS or WSL. On macOS, run bash first.</p>
      <h3>3. Set the regular API key</h3>
      <p>Run this in the terminal that will launch the harness. Use LEMONADE_API_KEY, never the admin key or browser password. Merge configuration examples; do not overwrite other providers.</p>
      <pre class="connection-key" tabindex="0"></pre>
      <p><a href="${docs}trust/" target="_blank" rel="noopener noreferrer">Browser and system trust instructions</a> · <a href="${docs}harnesses/" target="_blank" rel="noopener noreferrer">Full harness guide</a></p>
    </section>
    <section class="connection-client" aria-label="Selected harness instructions"><h3 class="connection-name"></h3><p class="connection-note"></p><h4 class="connection-file"></h4><pre class="connection-config" tabindex="0"></pre><h4>Start the harness</h4><pre class="connection-launch" tabindex="0"></pre><h4>Check the API connection first</h4><pre class="connection-test" tabindex="0"></pre><p>Expect model-list JSON. A 401 means the regular key is wrong; a certificate error means the CA path or server address needs checking. Restart clients after changing trust. Keep TLS verification enabled.</p><p class="connection-sources"></p><p>Client settings vary by version; check the linked sources.</p></section>
    </div>`;
  root.append(dialog);
  dialogs.set(root, dialog);
  const select = dialog.querySelector('[name="harness"]');
  const openCodeVersion = dialog.querySelector('[name="opencode-version"]');
  const model = dialog.querySelector('[name="model"]');
  const caPath = dialog.querySelector('[name="ca-path"]');
  for (const guide of harnessGuides(location.origin, model.value)) {
    const option = document.createElement('option'); option.value = guide.id; option.textContent = guide.name; select.append(option);
  }
  dialog.querySelector('.connection-key').textContent = 'read -rs -p "Regular Lemonade API key: " LEMONADE_API_KEY; echo\nexport LEMONADE_API_KEY';
  const render = () => {
    const guide = harnessGuides(location.origin, model.value, caPath.value, openCodeVersion.value).find(g => g.id === select.value);
    dialog.querySelector('.connection-opencode-version').hidden = select.value !== 'opencode';
    for (const [selector, value] of [['.connection-name', guide.name], ['.connection-note', guide.note], ['.connection-file', guide.file], ['.connection-config', guide.config], ['.connection-launch', guide.launch]]) dialog.querySelector(selector).textContent = value;
    dialog.querySelector('.connection-test').textContent = `printf 'header = "Authorization: Bearer %s"\\n' "$LEMONADE_API_KEY" | \\\n  curl --config - --fail-with-body --cacert ${("'" + caPath.value.replaceAll("'", "'\"'\"'") + "'")} \\\n  ${JSON.stringify(location.origin + '/v1/models')}`;
    const sources = dialog.querySelector('.connection-sources'); sources.replaceChildren();
    guide.sources.forEach((url, i) => { const a = document.createElement('a'); a.href = url; a.target = '_blank'; a.rel = 'noopener noreferrer'; a.textContent = `Source ${i + 1}`; sources.append(a, document.createTextNode(' ')); });
  };
  select.addEventListener('change', render); openCodeVersion.addEventListener('change', render); model.addEventListener('input', render); caPath.addEventListener('input', render); render();
  dialog.querySelectorAll('pre').forEach(pre => {
    const copy = document.createElement('button'); copy.type = 'button'; copy.className = 'connection-copy'; copy.textContent = 'Copy';
    copy.addEventListener('click', async () => { try { await navigator.clipboard.writeText(pre.textContent); copy.textContent = 'Copied'; } catch { copy.textContent = 'Select and copy text'; } });
    pre.after(copy);
  });
  const status = dialog.querySelector('.connection-status');
  const controller = new AbortController();
  fetch('/_lemongate/connection', { credentials: 'same-origin', mode: 'same-origin', redirect: 'error', cache: 'no-store', signal: AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]) })
    .then(async response => { if (!response.ok) throw new Error(); const value = await response.json(); if (!/^(?:[0-9A-F]{2}:){31}[0-9A-F]{2}$/.test(value.fingerprint)) throw new Error(); status.textContent = 'CA SHA-256: ' + value.fingerprint; })
    .catch(() => { status.textContent = 'Fingerprint unavailable. Reopen the guide after checking your browser login and certificate.'; });
  dialog.addEventListener('close', () => { controller.abort(); dialogs.delete(root); dialog.remove(); returnFocus.focus({ preventScroll: true }); });
  dialog.addEventListener('keydown', event => { event.stopPropagation(); });
  dialog.querySelector('.console-close').addEventListener('click', () => dialog.close());
  dialog.showModal();
}
