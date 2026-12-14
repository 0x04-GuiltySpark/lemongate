const MiB = 1024 * 1024;
const consoles = new WeakMap();

export const presets = [
  { label: 'List models', method: 'GET', path: '/v1/models', body: null },
  { label: 'List model aliases', method: 'GET', path: '/internal/aliases', body: null },
  { label: 'Create or update model alias', method: 'POST', path: '/internal/aliases', body: { alias: 'ALIAS_NAME', target: 'MODEL_NAME' } },
  { label: 'Remove model alias', method: 'DELETE', path: '/internal/aliases/ALIAS_NAME', body: null },
  { label: 'Alias request schema', method: 'GET', path: '/internal/routes?id=internal.aliases_create', body: null },
  { label: 'API routes and schemas', method: 'GET', path: '/internal/routes', body: null },
  { label: 'Generate speech', method: 'POST', path: '/v1/audio/speech', body: { model: 'kokoro-v1', voice: 'bm_george', input: 'Hello from LemonGate.', response_format: 'wav' } },
  { label: 'Read model options', method: 'GET', path: '/v1/models/MODEL_NAME/options', body: null },
  { label: 'Save model options', method: 'POST', path: '/v1/models/MODEL_NAME/options', body: { auto_evict: false } },
  { label: 'Pin loaded model', method: 'POST', path: '/internal/pin', body: { model_name: 'MODEL_NAME', pinned: true } },
  { label: 'Unpin loaded model', method: 'POST', path: '/internal/pin', body: { model_name: 'MODEL_NAME', pinned: false } },
];

export function requestSpec(origin, method, path, text) {
  if (!['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE'].includes(method)) throw new Error('Choose a supported HTTP method.');
  if (!path.startsWith('/') || path.startsWith('//') || /[\\\s#]/.test(path)) throw new Error('Enter a relative Lemonade API path, without an origin or fragment.');
  const url = new URL(path, origin);
  const decoded = decodeURIComponent(url.pathname);
  const supplied = decodeURIComponent(path.split('?')[0]);
  if (url.origin !== origin || !/^\/(?:v1|v0|api|internal)\//.test(decoded)
      || /[\u0000-\u001f\u007f\\]|\/\//.test(decoded) || /%25/i.test(url.pathname) || supplied.split('/').some(part => part === '.' || part === '..')) {
    throw new Error('Use a native /v1/, /api/ or /internal/ endpoint. Other destinations are unavailable.');
  }
  for (const key of url.searchParams.keys()) {
    if (/^(?:api_?key|access_token|token|key|authorization|password)$/i.test(key)) throw new Error('Use your browser session; do not put credentials in the URL.');
  }
  let body;
  if (!['GET', 'HEAD'].includes(method) && text.trim()) {
    if (new TextEncoder().encode(text).byteLength > MiB) throw new Error('Request JSON exceeds the 1 MiB console limit.');
    const parsed = JSON.parse(text);
    if (parsed?.stream === true || parsed?.stream_format === 'audio') throw new Error('Use buffered responses (stream: false). Streaming is not supported in this console yet.');
    body = text;
  }
  return { url: url.href, path: url.pathname + url.search, method, body };
}

export function destructiveRequest(method, path) {
  return method === 'DELETE' || /\/(?:delete|uninstall|unload|shutdown|cleanup-cache|reset)(?:\/|\?|$)/i.test(decodeURIComponent(path));
}

export async function readResponse(response, signal) {
  const type = (response.headers.get('Content-Type') || '').split(';')[0].trim().toLowerCase();
  if (type === 'text/event-stream') {
    await response.body?.cancel();
    throw new Error('Streaming response stopped. Set stream to false and resend.');
  }
  const audio = type.startsWith('audio/');
  const binary = audio || type === 'application/octet-stream';
  const limit = binary ? 32 * MiB : 2 * MiB;
  const advertised = Number(response.headers.get('Content-Length'));
  if (advertised > limit) {
    await response.body?.cancel();
    throw new Error(`Response exceeds the ${limit / MiB} MiB console limit.`);
  }
  const reader = response.body?.getReader();
  const chunks = [];
  let size = 0;
  if (reader) {
    try {
      while (true) {
        signal.throwIfAborted();
        const { value, done } = await reader.read();
        if (done) break;
        size += value.byteLength;
        if (size > limit) throw new Error(`Response exceeds the ${limit / MiB} MiB console limit.`);
        chunks.push(value);
      }
    } catch (error) {
      await reader.cancel().catch(() => {});
      throw error;
    } finally {
      reader.releaseLock();
    }
  }
  const blob = new Blob(chunks, { type: type || 'application/octet-stream' });
  let text = '';
  if (!binary) {
    text = await blob.text();
    try { text = JSON.stringify(JSON.parse(text), null, 2); } catch { /* Preserve native plain-text errors without rendering HTML. */ }
  }
  return { type, audio, binary, blob, text, size };
}

function createConsole(root, returnFocus) {
  const dialog = document.createElement('dialog');
  dialog.className = 'api-console';
  dialog.setAttribute('aria-labelledby', 'console-title');
  // Static first-party markup only. Requests and responses always use value/textContent.
  dialog.innerHTML = `
    <header class="console-header">
      <div><h2 id="console-title">API Console</h2><p>Native Lemonade API · <strong>Administrator session</strong></p></div>
      <button type="button" class="console-close" aria-label="Close API Console">✕</button>
    </header>
    <form class="console-form">
      <fieldset class="console-fields">
        <label>Preset<select name="preset" autofocus><option value="">Custom request</option></select></label>
        <div class="console-request">
          <label>Method<select name="method"><option>GET</option><option>POST</option><option>PUT</option><option>PATCH</option><option>DELETE</option><option>HEAD</option></select></label>
          <label>Endpoint<input name="endpoint" spellcheck="false" autocomplete="off" required aria-describedby="endpoint-help" value="/v1/models"></label>
        </div>
        <p id="endpoint-help" class="console-help">Same server only. No API key needed. Requests run with your browser’s administrator access.</p>
        <p class="console-help">Choose a schema preset for field details, or open the <a href="https://lemonade-server.ai/docs/api/internal/" target="_blank" rel="noopener noreferrer">API reference (new tab)</a>.</p>
        <label>JSON body<textarea name="body" rows="7" spellcheck="false" autocomplete="off" aria-describedby="body-help"></textarea></label>
        <p id="body-help" class="console-help">Replace MODEL_NAME and ALIAS_NAME before sending. GET and HEAD send no body.</p>
      </fieldset>
      <div class="console-actions"><button type="submit" class="console-send">Send request</button><button type="button" class="console-cancel" disabled>Cancel</button></div>
    </form>
    <section class="console-response" aria-label="API response">
      <div class="console-result-heading"><h3>Response</h3><span class="console-meta"></span></div>
      <p class="console-status" role="status" aria-live="polite">Choose an endpoint and send a request.</p>
      <pre tabindex="0" aria-label="Response body" hidden></pre>
      <div class="console-media" hidden><audio controls preload="metadata" hidden></audio><a class="console-download">Download response</a></div>
    </section>`;
  root.append(dialog);
  const form = dialog.querySelector('form');
  const fields = dialog.querySelector('fieldset');
  const preset = form.elements.preset;
  const method = form.elements.method;
  const endpoint = form.elements.endpoint;
  const body = form.elements.body;
  const send = dialog.querySelector('.console-send');
  const cancelButton = dialog.querySelector('.console-cancel');
  const status = dialog.querySelector('.console-status');
  const meta = dialog.querySelector('.console-meta');
  const output = dialog.querySelector('pre');
  const media = dialog.querySelector('.console-media');
  const audio = dialog.querySelector('audio');
  const download = dialog.querySelector('.console-download');
  let controller;
  let generation = 0;
  let audioURL;
  const releaseAudio = () => {
    audio.pause();
    audio.removeAttribute('src');
    audio.load();
    if (audioURL) URL.revokeObjectURL(audioURL);
    audioURL = undefined;
    download.removeAttribute('href');
    media.hidden = true;
    audio.hidden = true;
  };
  const setBusy = busy => {
    fields.disabled = busy;
    send.disabled = busy;
    cancelButton.disabled = !busy;
    form.setAttribute('aria-busy', String(busy));
  };
  const cancelRequest = () => {
    generation++;
    if (controller) {
      controller.abort();
      controller = undefined;
      status.textContent = 'Cancelled. Server actions already completed are not undone.';
    }
    setBusy(false);
  };
  const syncMethod = () => {
    body.readOnly = ['GET', 'HEAD'].includes(method.value);
    body.setAttribute('aria-disabled', String(body.readOnly));
  };
  for (const [index, item] of presets.entries()) {
    const option = document.createElement('option');
    option.value = String(index);
    option.textContent = item.label;
    preset.append(option);
  }
  preset.addEventListener('change', () => {
    if (preset.value === '') return;
    const item = presets[Number(preset.value)];
    method.value = item.method;
    endpoint.value = item.path;
    body.value = item.body ? JSON.stringify(item.body, null, 2) : '';
    syncMethod();
  });
  method.addEventListener('change', syncMethod);
  preset.value = '0';
  syncMethod();
  form.addEventListener('submit', async event => {
    event.preventDefault();
    if (controller) return;
    let request;
    try {
      request = requestSpec(location.origin, method.value, endpoint.value, body.value);
    } catch (error) {
      status.textContent = `Not sent: ${error.message}`;
      (error instanceof SyntaxError || error.message.includes('Request JSON') ? body : endpoint).focus();
      return;
    }
    if (destructiveRequest(request.method, request.path) && !window.confirm(`Send ${request.method} ${request.path}? This can unload/delete models or change the running server.`)) {
      status.textContent = 'Not sent.';
      return;
    }
    const id = ++generation;
    const active = new AbortController();
    controller = active;
    releaseAudio();
    output.hidden = true;
    output.textContent = '';
    meta.textContent = '';
    status.textContent = 'Sending…';
    setBusy(true);
    const started = performance.now();
    try {
      const response = await fetch(request.url, {
        method: request.method, body: request.body,
        headers: { Accept: 'application/json, audio/*, application/octet-stream, text/plain', ...(request.body === undefined ? {} : { 'Content-Type': 'application/json' }) },
        credentials: 'same-origin', mode: 'same-origin', redirect: 'error', cache: 'no-store', signal: active.signal,
      });
      const result = await readResponse(response, active.signal);
      if (id !== generation || !dialog.open) return;
      meta.textContent = `${request.method} ${request.path} · ${Math.round(performance.now() - started)} ms`;
      status.textContent = `HTTP ${response.status}${response.statusText ? ' ' + response.statusText : ''}${response.status === 401 ? ' — sign in again, then resend.' : ''}`;
      if (result.binary) {
        audioURL = URL.createObjectURL(result.blob);
        const extension = { 'audio/wav': 'wav', 'audio/x-wav': 'wav', 'audio/mpeg': 'mp3', 'audio/ogg': 'ogg', 'audio/flac': 'flac' }[result.type] || 'bin';
        download.href = audioURL;
        download.download = `lemongate-response.${extension}`;
        download.textContent = `Download ${result.audio ? 'audio' : 'response'} (${Math.ceil(result.size / 1024)} KiB)`;
        media.hidden = false;
        if (result.audio) { audio.src = audioURL; audio.hidden = false; }
      } else {
        output.textContent = result.text || '(Empty response)';
        output.hidden = false;
      }
    } catch (error) {
      if (id !== generation) return;
      status.textContent = error.name === 'AbortError' ? 'Cancelled.' : `Request failed: ${error.message}${error instanceof TypeError ? '. Check the connection or close the console and sign in again.' : ''}`;
    } finally {
      if (id === generation) { controller = undefined; setBusy(false); }
    }
  });
  cancelButton.addEventListener('click', cancelRequest);
  const finishClose = () => {
    cancelRequest();
    releaseAudio();
    output.textContent = '';
    output.hidden = true;
    meta.textContent = '';
    status.textContent = 'Choose an endpoint and send a request.';
    returnFocus.focus({ preventScroll: true });
  };
  const closeConsole = () => { dialog.close(); finishClose(); };
  dialog.querySelector('.console-close').addEventListener('click', closeConsole);
  dialog.addEventListener('close', () => { if (!dialog.open) finishClose(); });
  dialog.addEventListener('cancel', event => { event.preventDefault(); closeConsole(); });
  dialog.addEventListener('keydown', event => {
    event.stopPropagation();
    if (event.key === 'Escape') { event.preventDefault(); closeConsole(); }
  });
  window.addEventListener('pagehide', () => { cancelRequest(); releaseAudio(); });
  return dialog;
}

export function openConsole(root, returnFocus) {
  let dialog = consoles.get(root);
  if (!dialog) { dialog = createConsole(root, returnFocus); consoles.set(root, dialog); }
  if (!dialog.open) dialog.showModal();
}
