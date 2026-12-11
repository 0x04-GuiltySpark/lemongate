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
  logout.textContent = 'Log out of LemonGate';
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
  button.addEventListener('click', () => show(!isOpen()));
  shell.addEventListener('focusout', (event) => {
    if (!root.contains(event.relatedTarget)) show(false);
  });
  document.addEventListener('pointerdown', (event) => {
    if (!event.composedPath().includes(host)) show(false);
  });
  root.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && isOpen()) {
      event.preventDefault();
      button.focus();
      show(false);
    }
  });
})();
