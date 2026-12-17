(() => {
  if (document.getElementById('lemongate-session')) return;
  const assetVersion = new URL(document.currentScript?.src || location.href).searchParams.get('v');
  const assetURL = name => '/_lemongate/' + name + (assetVersion ? '?v=' + encodeURIComponent(assetVersion) : '');
  const host = document.createElement('div');
  host.id = 'lemongate-session';
  const root = host.attachShadow({ mode: 'open' });
  const style = document.createElement('link');
  style.rel = 'stylesheet';
  style.href = assetURL('session.css');
  const shell = document.createElement('div');
  shell.className = 'shell';
  const button = document.createElement('button');
  button.className = 'leaf-button';
  button.type = 'button';
  button.setAttribute('aria-label', 'LemonGate session menu');
  button.setAttribute('aria-controls', 'session-panel');
  button.setAttribute('aria-expanded', 'false');
  button.title = 'LemonGate';
  const vein = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  vein.setAttribute('viewBox', '0 0 56 56');
  vein.setAttribute('aria-hidden', 'true');
  vein.classList.add('veins');
  const path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  path.setAttribute('d', 'M7 7 43 43 M19 19 31 16 M28 28 25 41 M34 34 43 31');
  vein.append(path);
  button.append(vein);
  const panel = document.createElement('div');
  panel.id = 'session-panel';
  panel.inert = true;
  panel.setAttribute('aria-hidden', 'true');
  const apiConsole = document.createElement('button');
  apiConsole.type = 'button';
  apiConsole.className = 'menu-item';
  apiConsole.setAttribute('aria-haspopup', 'dialog');
  const consoleIcon = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  consoleIcon.setAttribute('viewBox', '0 0 24 24');
  consoleIcon.setAttribute('aria-hidden', 'true');
  consoleIcon.classList.add('logout-icon');
  const consolePath = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  consolePath.setAttribute('d', 'M4 4h16v16H4z M7 8l3 3-3 3 M12 15h5');
  consoleIcon.append(consolePath);
  apiConsole.append(consoleIcon, document.createTextNode('API Console'));
  const downloadCA = document.createElement('button');
  downloadCA.type = 'button';
  downloadCA.setAttribute('aria-haspopup', 'dialog');
  downloadCA.className = 'menu-item';
  const downloadIcon = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  downloadIcon.setAttribute('viewBox', '0 0 24 24');
  downloadIcon.setAttribute('aria-hidden', 'true');
  downloadIcon.classList.add('logout-icon');
  const downloadPath = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  downloadPath.setAttribute('d', 'M12 3v12 M7 10l5 5 5-5 M5 16v5h14v-5');
  downloadIcon.append(downloadPath);
  downloadCA.append(downloadIcon, document.createTextNode('Connect a harness'));
  const divider = document.createElement('hr');
  const logout = document.createElement('a');
  logout.href = '/auth/logout';
  logout.className = 'menu-item';
  const logoutIcon = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  logoutIcon.setAttribute('viewBox', '0 0 24 24');
  logoutIcon.setAttribute('aria-hidden', 'true');
  logoutIcon.classList.add('logout-icon');
  const logoutPath = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  logoutPath.setAttribute('d', 'M9 4H5a1 1 0 0 0-1 1v14a1 1 0 0 0 1 1h4 M14 8l4 4-4 4 M8 12h10');
  logoutIcon.append(logoutPath);
  logout.append(logoutIcon, document.createTextNode('Log out of LemonGate'));
  const footer = document.createElement('footer');
  footer.className = 'session-footer';
  footer.setAttribute('aria-live', 'polite');
  const version = document.createElement('span');
  version.textContent = 'LemonGate';
  const update = document.createElement('a');
  update.hidden = true;
  update.target = '_blank';
  update.rel = 'noopener noreferrer';
  footer.append(version, update);
  panel.append(apiConsole, downloadCA, divider, logout, document.createElement('hr'), footer);
  shell.append(button, panel);
  root.append(style, shell);
  document.body.append(host);

  const checkInterval = 3 * 60 * 60 * 1000;
  let lastCheck = 0;
  let checking = false;
  const checkRelease = async () => {
    if (checking || document.hidden || Date.now() - lastCheck < checkInterval) return;
    checking = true;
    lastCheck = Date.now();
    try {
      const response = await fetch('/_lemongate/version', {
        credentials: 'same-origin', mode: 'same-origin', redirect: 'error', cache: 'no-store',
        signal: AbortSignal.timeout(10000),
      });
      if (!response.ok) return;
      const status = await response.json();
      if (typeof status.version !== 'string' || status.version.length > 128) return;
      version.textContent = `LemonGate ${status.version}`;
      const available = status.update_available === true && typeof status.latest_version === 'string'
        && /^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/.test(status.latest_version);
      if (available) {
        update.textContent = `${status.latest_version} available · Upgrade ↗`;
        update.href = `https://github.com/Streaming-Tech/lemongate/releases/tag/${status.latest_version}`;
      }
      update.hidden = !available;
    } catch { /* Release checks must not interrupt the portal. */ }
    finally { checking = false; }
  };
  checkRelease();
  setInterval(checkRelease, checkInterval);
  document.addEventListener('visibilitychange', checkRelease);

  const isOpen = () => button.getAttribute('aria-expanded') === 'true';
  const show = (open) => {
    panel.inert = !open;
    panel.setAttribute('aria-hidden', String(!open));
    panel.classList.toggle('open', open);
    button.setAttribute('aria-expanded', String(open));
  };
  let hovered = false;
  let pinned = false;
  let leaveTimer;
  apiConsole.addEventListener('click', async () => {
    apiConsole.disabled = true;
    try {
      const { openConsole } = await import(assetURL('console.js'));
      pinned = false;
      hovered = false;
      show(false);
      openConsole(root, button);
    } catch {
      apiConsole.textContent = 'Could not open console. Reload and retry.';
    } finally { apiConsole.disabled = false; }
  });
  downloadCA.addEventListener('click', async () => {
    downloadCA.disabled = true;
    try {
      const { openConnection } = await import(assetURL('connect.js'));
      pinned = false;
      hovered = false;
      show(false);
      openConnection(root, button);
    } catch { downloadCA.textContent = 'Could not open guide. Reload and retry.'; }
    finally { downloadCA.disabled = false; }
  });
  shell.addEventListener('pointerenter', (event) => {
    clearTimeout(leaveTimer);
    if (event.pointerType === 'touch') return;
    hovered = true;
    if (matchMedia('(prefers-reduced-motion: reduce)').matches || button.getBoundingClientRect().width >= 56) show(true);
  });
  button.addEventListener('transitionend', (event) => {
    if (event.propertyName === 'width' && hovered) show(true);
  });
  shell.addEventListener('pointerleave', () => {
    hovered = false;
    // Allow pointer travel from the leaf into the wider dropdown.
    leaveTimer = setTimeout(() => {
      if (!hovered && !pinned && !root.activeElement) show(false);
    }, 150);
  });
  button.addEventListener('click', () => {
    pinned = !pinned;
    show(pinned);
  });
  shell.addEventListener('focusout', (event) => {
    if (!root.contains(event.relatedTarget)) {
      pinned = false;
      show(false);
    }
  });
  document.addEventListener('pointerdown', (event) => {
    if (!event.composedPath().includes(host)) {
      pinned = false;
      show(false);
    }
  });
  root.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && isOpen()) {
      event.preventDefault();
      button.focus();
      pinned = false;
      show(false);
    }
  });
})();
