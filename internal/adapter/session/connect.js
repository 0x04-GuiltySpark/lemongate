const dialogs = new WeakMap();
const docs = 'https://streaming-tech.github.io/lemongate/docs/';

// Provider examples follow the linked upstream documentation. Values are text,
// never executable markup; credentials stay in the client's own setup flow.
export function harnessGuides(origin, model, caPath = '/ABSOLUTE/PATH/lemongate-root.crt', openCodeVersion = 'v2') {
  const q = JSON.stringify;
  const sh = value => "'" + value.replaceAll("'", "'\"'\"'") + "'";
  const base = origin + '/v1';
  const guides = [
    { id: 'opencode', name: 'OpenCode', file: 'In OpenCode: select the lemonade provider and model', note: 'Install the plugin once using the command below. It reads the saved host and regular API key and discovers Lemonade models. Then select lemonade and your model in OpenCode; no new provider block is needed. Update or remove any existing lemonade provider block: the plugin preserves it, including its old endpoint and credentials. Keep your CA and regular key in the launch environment.',
      setup: 'opencode plugin add opencode-lemonade',
      config: `Provider: lemonade\nModel: ${model}\nServer: ${base}`,
      launch: 'opencode --standalone',
      sources: ['https://github.com/abn/opencode-lemonade/blob/main/README.md', 'https://opencode.ai/docs/network'] },
    { id: 'hermes', name: 'Hermes', file: 'Add these TLS fields to the lemonade entry in custom_providers', note: 'Run the Hermes setup wizard (hermes model), add a Custom endpoint named lemonade using this server’s /v1 URL, and enter your regular Lemonade API key and model there. Hermes stores the key separately and keeps its reference in the configuration. Keep that reference. Then use the web UI configuration editor or ~/.hermes/config.yaml to add only the TLS fields below to the existing provider. Do not replace the entry or create a duplicate.',
      setup: 'hermes model',
      config: `# Endpoint to enter in the wizard: ${base}\n# Model to select: ${q(model)}\n# Add inside the existing lemonade provider entry:\nssl_ca_cert: ${q(caPath)}\nssl_verify: true`,
      launch: 'hermes', sources: ['https://github.com/NousResearch/hermes-agent/blob/main/hermes_cli/config.py', 'https://hermesagent.com/docs/user-guide/configuration'] },
    { id: 'dsh', name: 'DeepSeek Harness (DSH)', file: 'In DSH: Settings → Models', note: 'Start DSH with the CA setting below. In its web UI, open Settings → Models and add a custom OpenAI-compatible provider named lemonade. Enter the connection details below and your regular Lemonade API key there, then select the model. No provider file edits or API-key environment variables are needed.',
      setup: 'dsh web',
      config: `Provider name: lemonade\nBase URL: ${base}\nAPI: OpenAI-compatible (chat completions)\nModel ID: ${model}\nAPI key: your regular Lemonade API key`,
      launch: '', sources: ['https://github.com/deepseek-ai/deepseek-harness/blob/master/docs/user/guide/providers.md', 'https://nodejs.org/api/cli.html#node_extra_ca_certsfile'] },
    { id: 'pi', name: 'Pi', file: 'Merge into ~/.pi/agent/models.json', note: 'Lemonade has an official Pi integration. For remote HTTPS, configure this provider on the harness computer, start Pi with the CA environment, then choose lemonade and your model in /model.',
      config: JSON.stringify({ providers: { lemonade: { baseUrl: base, api: 'openai-completions', apiKey: '${LEMONADE_API_KEY}', compat: { supportsStore: false, maxTokensField: 'max_tokens' }, models: [{ id: model, contextWindow: 32768, maxTokens: 4096 }] } } }, null, 2),
      launch: 'pi', sources: ['https://github.com/lemonade-sdk/lemonade/blob/main/docs/integrations/pi.md', 'https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md', 'https://nodejs.org/api/cli.html#node_extra_ca_certsfile'] },
    { id: 'openclaw', name: 'OpenClaw', file: 'In the onboarding wizard: Custom Provider', note: 'Run the wizard with the CA setting below. Choose Custom Provider (under More… if shown), enter these details and your regular Lemonade API key, then save. Let OpenClaw manage the provider and credentials. If you use its background service, give that service the CA environment setting and restart it; a terminal export may not reach the service.',
      setup: 'openclaw onboard',
      config: `Provider name: lemonade\nBase URL: ${base}\nCompatibility: OpenAI-compatible (chat completions)\nModel ID: ${model}\nAPI key: your regular Lemonade API key`,
      launch: 'openclaw gateway run', sources: ['https://docs.openclaw.ai/start/wizard', 'https://docs.openclaw.ai/help/environment', 'https://nodejs.org/api/cli.html#node_extra_ca_certsfile'] },
    { id: 'paperclip', name: 'Paperclip', file: 'Environment setting in ~/paperclip.env', note: 'An environment file is one way to pass TLS settings into the Paperclip process; make sure its launcher actually loads that file. Configure the Lemonade URL, model and regular API key in Paperclip’s agent/provider settings. For a remote or containerised agent, the CA file must exist on its execution host too.',
      config: `# Lemonade URL for the agent: ${base}\n# Model: ${q(model)}\nNODE_EXTRA_CA_CERTS=${sh(caPath)}`,
      launch: 'set -a\n. "$HOME/paperclip.env"\nset +a\npaperclipai run', sources: ['https://github.com/paperclipai/paperclip-docs/blob/main/docs/reference/adapters/pi.md', 'https://github.com/paperclipai/paperclip-docs/blob/main/docs/reference/deploy/environment-variables.md'] },
  ];
  if (openCodeVersion === 'v1') Object.assign(guides[0], {
    file: 'Merge into opencode.json (OpenCode v1; manual provider)',
    setup: '',
    note: 'Run opencode --version to check your version. This v1 recipe is a manual provider; the v2 plugin uses a different lifecycle and cannot be installed on v1. Restart OpenCode after setting its CA file.',
    config: JSON.stringify({ provider: { lemonade: { name: 'Lemonade', npm: '@ai-sdk/openai-compatible', options: { baseURL: base, apiKey: '{env:LEMONADE_API_KEY}' }, models: { [model]: { name: model } } } }, model: 'lemonade/' + model }, null, 2),
    launch: 'opencode',
    sources: ['https://opencode.ai/v1/docs/providers/', 'https://opencode.ai/v1/docs/network/'],
  });
  for (const guide of guides) {
    guide.environment = guide.id === 'opencode' ? `export LEMONADE_HOST=${sh(origin)}\nexport LEMONADE_API_KEY='YOUR_REGULAR_API_KEY'` : guide.id === 'pi' ? "export LEMONADE_API_KEY='YOUR_REGULAR_API_KEY'" : '';
    guide.trustText = guide.id === 'hermes'
      ? 'Hermes uses a provider-specific CA setting. Point ssl_ca_cert at this root certificate (or a CA bundle) and keep ssl_verify enabled. Set this on the existing lemonade provider through the configuration UI or file; its wizard keeps the API key in Hermes’s own credential storage.'
      : 'NODE_EXTRA_CA_CERTS lets this client trust your root CA alongside normal public CAs. Set it before the client starts, in the environment used by its launcher. The CA identifies your HTTPS server; the API key controls access.';
    guide.caEnvironment = `export NODE_EXTRA_CA_CERTS=${sh(caPath)}`;
    const commands = { pi: 'pi', opencode: openCodeVersion === 'v1' ? 'opencode' : 'opencode --standalone', dsh: 'dsh web', openclaw: 'openclaw gateway run', paperclip: 'paperclipai run' };
    guide.wrapper = `#!/usr/bin/env bash\n${guide.caEnvironment}\nexec ${commands[guide.id] || 'hermes'} "$@"`;
    guide.systemd = `[Service]\nEnvironment=${q('NODE_EXTRA_CA_CERTS=' + caPath.replaceAll('%', '%%'))}`;
  }
  return guides;
}

// Compare the certificate DER fingerprint, matching OpenSSL and server metadata.
export function certificateCommands(origin, caPath, fingerprint, tool = 'curl') {
  const sh = value => "'" + value.replaceAll("'", "'\"'\"'") + "'";
  const file = sh(caPath);
  const url = sh(origin + '/_lemongate/ca.crt');
  const fetch = tool === 'wget'
    ? `wget --no-check-certificate -O ${file} ${url}`
    : `curl -fkSL -o ${file} ${url}`;
  const download = `mkdir -p -- "$(dirname -- ${file})" &&\n  ${fetch}`;
  const digest = /^(?:[0-9A-F]{2}:){31}[0-9A-F]{2}$/.test(fingerprint) ? fingerprint.replaceAll(':', '').toLowerCase() : '';
  const verify = digest ? `actual=$(openssl x509 -in ${file} -outform DER | openssl dgst -sha256 -r) &&\n  [ "\${actual%% *}" = '${digest}' ] &&\n  printf 'Certificate verified\\n' || { printf 'Verification failed: do not trust this file\\n' >&2; false; }` : '';
  return { download, verify };
}

export function clientSetupCommand(client, caPath, tool = 'curl') {
  if (!caPath.trim() || !['pi', 'opencode', 'dsh', 'hermes', 'openclaw', 'paperclip'].includes(client)) return '';
  const sh = value => "'" + value.replaceAll("'", "'\"'\"'") + "'";
  const fetch = tool === 'wget' ? 'wget -qO-' : 'curl -fsSL';
  return `set -o pipefail\n${fetch} https://github.com/Streaming-Tech/lemongate/releases/latest/download/setup-client.py | \\\n  python3 - --client ${sh(client)} --ca-file ${sh(caPath)} && . "$HOME/.profile"`;
}

export function openConnection(root, returnFocus) {
  let dialog = dialogs.get(root);
  if (dialog) { if (!dialog.open) dialog.showModal(); return; }
  dialog = document.createElement('dialog');
  dialog.className = 'api-console connection-guide';
  dialog.setAttribute('aria-labelledby', 'connection-title');
  dialog.innerHTML = `
    <header class="console-header"><div><h2 id="connection-title">Connect a harness</h2><p>Download the certificate, choose your client and set up HTTPS trust.</p></div><button type="button" class="console-close" aria-label="Close connection guide">×</button></header>
    <nav class="connection-tabs" role="tablist" aria-label="Connection setup stages">
      ${['Certificate', 'Client', 'Configure', 'Test'].map((name, i) => `<button type="button" role="tab" id="connection-tab-${i}" aria-controls="connection-panel-${i}" aria-selected="${i === 0}" tabindex="${i === 0 ? 0 : -1}"><span>${i + 1}</span>${name}</button>`).join('')}
    </nav>
    <div class="connection-pages">
      <section role="tabpanel" id="connection-panel-0" aria-labelledby="connection-tab-0">
        <h3>Download and verify the CA</h3><p>Download on the computer running your harness, using the button or command below. Then verify the file.</p>
        <div class="certificate-layout">
          <div class="connection-step"><h4>Download in your browser</h4><a class="connection-download" href="/_lemongate/ca.crt" download="lemongate-root.crt">Download certificate</a><p>Save or move the file to your chosen path.</p><ul class="certificate-paths"><li><strong>Temporary:</strong> <code>/tmp/lemongate-root.crt</code></li><li><strong>Home (recommended):</strong> <code>~/.config/certs/lemongate-root.crt</code></li><li><strong>Debian / Ubuntu:</strong> <code>/usr/local/share/ca-certificates/lemongate-root.crt</code></li><li><strong>Fedora / RHEL:</strong> <code>/etc/pki/ca-trust/source/anchors/lemongate-root.crt</code></li></ul><p class="certificate-path-note">System paths may need sudo. <a href="${docs}trust/#system-and-browser-trust" target="_blank" rel="noopener noreferrer">More platforms and install commands ↗</a></p></div>
          <div class="connection-step certificate-options"><h4>Download options</h4><label>Command tool<select name="download-tool"><option value="curl">curl</option><option value="wget">wget</option></select></label><label>Certificate file path on the harness host<input name="download-path" value="/ABSOLUTE/PATH/lemongate-root.crt" maxlength="1024" spellcheck="false"></label></div>
        </div>
        <h4>Or download in a terminal</h4>
        <pre class="connection-download-command" tabindex="0"></pre>
        <p class="certificate-bootstrap">The command skips HTTPS verification for this first download only. Do not use the certificate until the check below passes.</p>
        <section class="certificate-check" aria-label="Verify downloaded certificate"><h4>Verify either download</h4><p>Run this check on the downloaded file using OpenSSL.</p><p class="connection-status" role="status">Loading SHA-256 fingerprint…</p><pre class="connection-verify-command" tabindex="0"></pre><p>Continue when it prints <strong>Certificate verified</strong>.</p></section>
        <p class="certificate-help">Certificate warning on this browser? <a href="${docs}troubleshooting/#export-the-ca-over-ssh-fallback" target="_blank" rel="noopener noreferrer">Verify the fingerprint over SSH ↗</a> before trusting this page. <a href="${docs}trust/" target="_blank" rel="noopener noreferrer">Trust instructions ↗</a></p>
      </section>
      <section role="tabpanel" id="connection-panel-1" aria-labelledby="connection-tab-1" hidden>
        <h3>Choose your client and model</h3><p>Choose your client, model and certificate path. These values fill in the commands and settings in Configure.</p>
        <div class="connection-form-grid"><label>Harness<select name="harness"></select></label>
        <label class="connection-opencode-version">OpenCode version<select name="opencode-version"><option value="v2">v2</option><option value="v1">v1</option></select></label>
        <label>Lemonade model ID or alias<input name="model" value="MODEL_NAME" maxlength="256" spellcheck="false"></label>
        <label>Root certificate path on the harness host<input name="ca-path" value="/ABSOLUTE/PATH/lemongate-root.crt" aria-describedby="connection-ca-help" maxlength="1024" spellcheck="false"></label></div>
        <p id="connection-ca-help">Pre-filled from Certificate. If needed, enter a different absolute path to the verified file on your harness computer.</p>
        <p>Use an exact Lemonade model ID or alias. If a template includes context/output limits, replace them with your model’s actual limits.</p>
      </section>
      <section role="tabpanel" id="connection-panel-2" aria-labelledby="connection-tab-2" hidden>
        <h3>Configure <span class="connection-name"></span></h3>
        <label>TLS setup method<select name="trust-setup"><option value="script">Quick setup command</option><option value="manual">Manual setup</option></select></label>
        <section class="connection-config-section connection-auto"><h4>Configure TLS automatically</h4><p>Run in Bash on your harness computer. Requires Python 3.9+; no sudo needed.</p><pre class="connection-auto-command" tabindex="0"></pre><p class="connection-auto-status" role="status"></p><p class="connection-auto-client-help"></p></section>
        <div class="connection-manual">
          <h4>How this client trusts HTTPS</h4><p class="connection-trust-text"></p>
          <div class="connection-launch-options">
            <h4>Choose a launch method</h4><p>Choose one option below, or <a href="${docs}trust/" target="_blank" rel="noopener noreferrer">use system trust ↗</a>.</p>
            <h5>Terminal or shell startup file</h5><p>An export in a terminal applies to that shell and its children. Add it to ~/.bashrc or ~/.profile if you want future Bash sessions to inherit it. Other shells have their own startup files.</p><pre class="connection-ca-environment" tabindex="0"></pre>
            <h5>Wrapper launcher</h5><p>A wrapper keeps trust local to this client. Save the example as an executable script, then point your terminal, service or orchestrator at that script.</p><pre class="connection-wrapper-example" tabindex="0"></pre>
            <h5>systemd service or container</h5><p>Services may not inherit your shell environment. Set this in the client’s unit, then reload and restart it. Containers need the variable and a mounted CA at the matching in-container path.</p><pre class="connection-systemd-example" tabindex="0"></pre>
          </div>
          <div class="connection-config-section connection-environment"><h4>Provider variables</h4><p>Set these in the environment that starts your client, or use a private environment file. Use your regular Lemonade API key, never the admin key or browser password.</p><pre class="connection-key" tabindex="0"></pre></div>
          <div class="connection-config-section"><h4>Client connection settings</h4><p class="connection-note"></p><div class="connection-setup"><pre class="connection-setup-command" tabindex="0"></pre></div><h5 class="connection-file"></h5><p>Use the values below in your client’s setup. Merge file examples into your existing configuration.</p><pre class="connection-config" tabindex="0"></pre></div>
          <div class="connection-config-section connection-launch-section"><h4>Example start command</h4><p>After choosing a trust method and saving the connection settings, start or restart the client in that environment.</p><pre class="connection-launch" tabindex="0"></pre></div>
        </div>
        <p class="connection-sources"></p><p>Client settings vary by version; check the linked sources.</p>
      </section>
      <section role="tabpanel" id="connection-panel-3" aria-labelledby="connection-tab-3" hidden>
        <h3>Check your connection</h3><p>Optional: run this command to check HTTPS and list available models. Enter your regular Lemonade API key when prompted.</p><pre class="connection-test" tabindex="0"></pre>
        <div class="connection-results"><h4>What the result means</h4><dl><dt>Model-list JSON</dt><dd>HTTPS and the regular API key are working.</dd><dt>401 response</dt><dd>Check your regular Lemonade API key.</dd><dt>Certificate error</dt><dd>Check the CA file path and use a saved HTTPS hostname or IP address.</dd></dl></div>
        <p>If the check succeeds, restart your harness and try connecting.</p><a href="${docs}harnesses/" target="_blank" rel="noopener noreferrer">Full harness guide ↗</a>
      </section>
    </div>
    <footer class="connection-navigation"><span class="connection-progress" role="status" aria-live="polite"></span><div><button type="button" class="connection-back">Back</button><button type="button" class="connection-next">Next: Client →</button></div></footer>`;
  root.append(dialog);
  dialogs.set(root, dialog);
  const tabs = [...dialog.querySelectorAll('[role="tab"]')];
  const panels = [...dialog.querySelectorAll('[role="tabpanel"]')];
  let stage = 0;
  const showStage = (index, focusPanel = false) => {
    stage = index;
    tabs.forEach((tab, i) => { tab.setAttribute('aria-selected', String(i === stage)); tab.tabIndex = i === stage ? 0 : -1; panels[i].hidden = i !== stage; });
    dialog.querySelector('.connection-back').disabled = stage === 0;
    dialog.querySelector('.connection-next').textContent = stage === 3 ? 'Close guide' : `Next: ${['Certificate', 'Client', 'Configure', 'Test'][stage + 1]} →`;
    dialog.querySelector('.connection-progress').textContent = `Step ${stage + 1} of 4`;
    dialog.querySelector('.connection-pages').scrollTop = 0;
    if (focusPanel) { const heading = panels[stage].querySelector('h3'); heading.tabIndex = -1; heading.focus({ preventScroll: true }); }
  };
  tabs.forEach((tab, i) => {
    tab.addEventListener('click', () => showStage(i));
    tab.addEventListener('keydown', event => {
      let next;
      if (event.key === 'ArrowRight') next = (i + 1) % tabs.length;
      if (event.key === 'ArrowLeft') next = (i + tabs.length - 1) % tabs.length;
      if (event.key === 'Home') next = 0;
      if (event.key === 'End') next = tabs.length - 1;
      if (next !== undefined) { event.preventDefault(); showStage(next); tabs[next].focus(); }
    });
  });
  dialog.querySelector('.connection-back').addEventListener('click', () => showStage(stage - 1, true));
  dialog.querySelector('.connection-next').addEventListener('click', () => stage === 3 ? dialog.close() : showStage(stage + 1, true));
  showStage(0);
  const select = dialog.querySelector('[name="harness"]');
  const openCodeVersion = dialog.querySelector('[name="opencode-version"]');
  const model = dialog.querySelector('[name="model"]');
  const trustSetup = dialog.querySelector('[name="trust-setup"]');
  const caPath = dialog.querySelector('[name="ca-path"]');
  const downloadPath = dialog.querySelector('[name="download-path"]');
  const downloadTool = dialog.querySelector('[name="download-tool"]');
  let fingerprint = '';
  const renderCertificate = () => {
    const commands = certificateCommands(location.origin, downloadPath.value, fingerprint, downloadTool.value);
    dialog.querySelector('.connection-download-command').textContent = commands.download;
    const verify = dialog.querySelector('.connection-verify-command');
    verify.textContent = commands.verify;
    verify.hidden = !commands.verify;
  };
  for (const guide of harnessGuides(location.origin, model.value)) {
    const option = document.createElement('option'); option.value = guide.id; option.textContent = guide.name; select.append(option);
  }

  const render = () => {
    renderCertificate();
    const bundled = trustSetup.value === 'script';
    const guide = harnessGuides(location.origin, model.value, caPath.value, openCodeVersion.value).find(g => g.id === select.value);
    dialog.querySelector('.connection-auto').hidden = !bundled;
    const auto = dialog.querySelector('.connection-auto-command');
    auto.textContent = clientSetupCommand(guide.id, caPath.value, downloadTool.value);
    auto.hidden = !auto.textContent;
    dialog.querySelector('.connection-auto-status').textContent = auto.textContent ? '' : 'Enter the local root certificate path in Client.';
    dialog.querySelector('.connection-auto-client-help').textContent = guide.id === 'hermes'
      ? 'First run hermes model to add a provider named lemonade with your endpoint, model and regular API key. Then run the command above and restart Hermes. If your version lacks the configuration CLI, choose Manual setup.'
      : 'Next, set your Lemonade endpoint, model and regular API key in the client. Choose Manual setup above for client-specific guidance or service and container setups.';
    dialog.querySelector('.connection-manual').hidden = bundled;
    dialog.querySelector('.connection-trust-text').textContent = guide.trustText;
    dialog.querySelector('.connection-launch-options').hidden = guide.id === 'hermes';
    dialog.querySelector('.connection-ca-environment').textContent = guide.caEnvironment;
    dialog.querySelector('.connection-wrapper-example').textContent = guide.wrapper;
    dialog.querySelector('.connection-systemd-example').textContent = guide.systemd;
    dialog.querySelector('.connection-key').textContent = guide.environment;
    const managed = ['hermes', 'dsh', 'openclaw', 'paperclip'].includes(guide.id);
    const testCA = bundled ? '"$HOME/.config/certs/ca-bundle.pem"' : ("'" + caPath.value.replaceAll("'", "'\"'\"'") + "'");
    dialog.querySelector('.connection-environment').hidden = managed;
    dialog.querySelector('.connection-launch-section').hidden = !guide.launch;
    dialog.querySelector('.connection-setup').hidden = !guide.setup;
    dialog.querySelector('.connection-setup-command').textContent = guide.setup || '';
    dialog.querySelector('.connection-opencode-version').hidden = select.value !== 'opencode';
    for (const [selector, value] of [['.connection-name', guide.name], ['.connection-note', guide.note], ['.connection-file', guide.file], ['.connection-config', guide.config], ['.connection-launch', guide.launch]]) dialog.querySelector(selector).textContent = value;
    dialog.querySelector('.connection-test').textContent = `read -rs -p "Regular Lemonade API key (for this check only): " LEMONADE_API_KEY; echo\nprintf 'header = "Authorization: Bearer %s"\\n' "$LEMONADE_API_KEY" | \\\n  curl --config - --fail-with-body --cacert ${testCA} \\\n  ${JSON.stringify(location.origin + '/v1/models')}`;
    const sources = dialog.querySelector('.connection-sources'); sources.replaceChildren();
    guide.sources.forEach((url, i) => { const a = document.createElement('a'); a.href = url; a.target = '_blank'; a.rel = 'noopener noreferrer'; a.textContent = `Source ${i + 1}`; sources.append(a, document.createTextNode(' ')); });
  };
  trustSetup.addEventListener('change', render); select.addEventListener('change', render); openCodeVersion.addEventListener('change', render); model.addEventListener('input', render); caPath.addEventListener('input', render);
  downloadPath.addEventListener('input', () => { caPath.value = downloadPath.value; render(); });
  downloadTool.addEventListener('change', render); render();
  const status = dialog.querySelector('.connection-status');
  const controller = new AbortController();
  fetch('/_lemongate/connection', { credentials: 'same-origin', mode: 'same-origin', redirect: 'error', cache: 'no-store', signal: AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]) })
    .then(async response => { if (!response.ok) throw new Error(); const value = await response.json(); if (!/^(?:[0-9A-F]{2}:){31}[0-9A-F]{2}$/.test(value.fingerprint)) throw new Error(); fingerprint = value.fingerprint; status.textContent = 'SHA-256: ' + fingerprint; render(); })
    .catch(() => { status.textContent = 'Fingerprint unavailable. Reopen the guide after checking your browser login and certificate.'; });
  dialog.addEventListener('close', () => { controller.abort(); dialogs.delete(root); dialog.remove(); returnFocus.focus({ preventScroll: true }); });
  dialog.addEventListener('keydown', event => { event.stopPropagation(); });
  dialog.querySelector('.console-close').addEventListener('click', () => dialog.close());
  dialog.showModal();
}
