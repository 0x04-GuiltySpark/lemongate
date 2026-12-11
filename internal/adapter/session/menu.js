(() => {
  if (document.getElementById('lemongate-session')) return;
  const host = document.createElement('div');
  host.id = 'lemongate-session';
  const root = host.attachShadow({ mode: 'open' });
  const style = document.createElement('link');
  style.rel = 'stylesheet';
  style.href = '/_lemongate/session.css';
  const shell = document.createElement('div');
  shell.className = 'shell';
  const button = document.createElement('button');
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
  const logout = document.createElement('a');
  logout.href = '/auth/logout';
  const logoutIcon = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  logoutIcon.setAttribute('viewBox', '0 0 24 24');
  logoutIcon.setAttribute('aria-hidden', 'true');
  logoutIcon.classList.add('logout-icon');
  const logoutPath = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  logoutPath.setAttribute('d', 'M9 4H5a1 1 0 0 0-1 1v14a1 1 0 0 0 1 1h4 M14 8l4 4-4 4 M8 12h10');
  logoutIcon.append(logoutPath);
  logout.append(logoutIcon, document.createTextNode('Log out of LemonGate'));
  panel.append(logout);
  shell.append(button, panel);
  root.append(style, shell);
  document.body.append(host);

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
