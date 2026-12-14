import React, {useState} from 'react';
import Layout from '@theme/Layout';
import Link from '@docusaurus/Link';
import Heading from '@theme/Heading';
import useBaseUrl from '@docusaurus/useBaseUrl';
import chatImage from '../../../docs/screenshots/logout-menu.png';
import loginImage from '../../../docs/screenshots/login.png';
import apiConsoleImage from '../../../docs/screenshots/api-console.png';
import styles from './index.module.css';

const installer = `curl -fsSL --proto '=https' --tlsv1.2 \\
  https://raw.githubusercontent.com/Streaming-Tech/lemongate/master/install.sh | sudo bash`;

function Icon({kind}) {
  const paths = {
    lock: 'M7 10V7a5 5 0 0 1 10 0v3M5 10h14v11H5zM12 14v3',
    terminal: 'M3 4h18v16H3zM7 8l4 4-4 4M13 16h4',
    shield: 'M12 2l8 3v6c0 5-4 8-8 11C8 19 4 16 4 11V5zM8 12l3 3 5-6',
    chart: 'M4 3v18h17M8 16v-4M13 16V8M18 16V5',
  };
  return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={paths[kind]}/></svg>;
}

export default function Home() {
  const [copied, setCopied] = useState(false);
  const [copyFailed, setCopyFailed] = useState(false);
  async function copyInstaller() {
    try {
      await navigator.clipboard.writeText(installer);
      setCopied(true);
      setCopyFailed(false);
    } catch { setCopyFailed(true); }
  }
  return (
    <Layout title="HTTPS and browser login for Lemonade Server" description="A reverse proxy for Lemonade Server on your LAN. Adds HTTPS and a browser password login while Lemonade continues to validate API keys.">
      <main className={styles.home}>
        <section className={styles.hero} aria-labelledby="hero-title">
          <div className={styles.heroCopy}>
            <p className={styles.eyebrow}>A reverse proxy for Lemonade Server</p>
            <h1 id="hero-title">Lemonade Server.<br/><span>On your LAN,<br/>over HTTPS.</span></h1>
            <p className={styles.lead}>Access Lemonade’s Web UI over HTTPS with a browser password instead of entering the admin API key.</p>
            <p className={styles.intro}>Lemonade already checks your API keys. LemonGate keeps the admin key on the server and adds TLS for browsers and API clients.</p>
            <div className={styles.actions}>
              <Link className="button button--primary button--lg" to="/docs/getting-started">Get started <span aria-hidden="true">→</span></Link>
              <Link className={styles.textLink} to="#features">Features <span aria-hidden="true">↓</span></Link>
            </div>
            <p className={styles.finePrint}>Open source. Self-hosted. Built for Linux.</p>
          </div>
          <div className={styles.heroVisual}>
            <div className={styles.windowBar}><span className={styles.windowDots} aria-hidden="true">● ● ●</span><span>Lemonade Web UI via LemonGate</span><Icon kind="lock"/></div>
            <img className={styles.heroScreenshot} src={chatImage} alt="Lemonade chat with LemonGate’s corner leaf menu open" width="1600" height="499" fetchPriority="high"/>
            <div className={styles.visualCaption}><img src={useBaseUrl('/img/lemongate.png')} alt="" width="44" height="48"/><div><strong>Lemonade, behind LemonGate</strong><span>HTTPS, with the corner menu for LemonGate tools.</span></div></div>
          </div>
        </section>

        <section className={styles.connection} aria-label="How LemonGate connects your laptop to Lemonade">
          <div><span className={styles.nodeLabel}>Your laptop</span><strong>Browser & AI harnesses</strong></div>
          <span className={styles.connectionArrow}>HTTPS <span aria-hidden="true">→</span></span>
          <div className={styles.gatewayNode}><img src={useBaseUrl('/img/lemongate.png')} alt="" width="32" height="35"/><div><span className={styles.nodeLabel}>HTTPS endpoint</span><strong>LemonGate</strong></div></div>
          <span className={styles.connectionArrow}>Loopback <span aria-hidden="true">→</span></span>
          <div><span className={styles.nodeLabel}>Your Linux server</span><strong>Native Lemonade</strong></div>
        </section>

        <section className={styles.featureSection} aria-labelledby="features">
          <div className={styles.sectionHeading}><p className={styles.eyebrow}>Browser and API access</p><Heading as="h2" id="features">HTTPS and a browser login.</Heading><p>Lemonade manages models, backends and API keys. LemonGate proxies requests to its local listener.</p></div>
          <div className={styles.accessLayout}>
            <figure className={styles.loginFigure}><img src={loginImage} alt="LemonGate’s password-only browser login" width="1600" height="436" loading="lazy"/><figcaption>Sign in with your LemonGate browser password.</figcaption></figure>
            <div className={styles.accessCopy}>
              <div className={styles.feature}><Icon kind="lock"/><div><h3>Browser login</h3><p>Sign in with your LemonGate password to manage models and backends. The administrator API key stays on the server.</p></div></div>
              <div className={styles.feature}><Icon kind="terminal"/><div><h3>API clients</h3><p>Connect OpenAI-compatible clients over HTTPS using Lemonade’s regular API key. Stream inference, discover models and read statistics.</p></div></div>
              <div className={styles.feature}><Icon kind="shield"/><div><h3>HTTPS certificates</h3><p>A local CA issues and renews certificates for your saved hostnames and IP addresses. Trust it once on your laptop.</p></div></div>
              <Link className={styles.textLink} to="/docs/security">How HTTPS and API keys work <span aria-hidden="true">→</span></Link>
            </div>
          </div>
        </section>

        <section className={styles.consoleSection} aria-labelledby="console-title">
          <div className={styles.sectionHeading}><p className={styles.eyebrow}>API Console</p><h2 id="console-title">Call Lemonade’s API<br/>from your browser.</h2><p>Use API features the Web UI does not yet cover, such as model aliases in Lemonade 2026.50.10. Choose a request, edit its JSON and read the response beside the live API reference.</p><Link className={styles.textLink} to="/docs/api-console">Use the API Console →</Link></div>
          <figure className={styles.consoleFigure}><img src={apiConsoleImage} alt="LemonGate API Console with a model-list request, JSON response and live endpoint reference" width="1719" height="1298" loading="lazy"/><figcaption>Open the green corner leaf → API Console. Your browser session supplies administration access.</figcaption></figure>
        </section>

        <section className={styles.toolsSection} aria-labelledby="tools-title">
          <div className={styles.toolsIntro}><p className={styles.eyebrow}>Installation and monitoring</p><h2 id="tools-title">Setup, upgrades<br/>and metrics.</h2></div>
          <div className={styles.toolList}>
            <article><span className={styles.toolNumber}>01</span><div><h3>Prometheus metrics</h3><p>Scrape Lemonade’s metrics over HTTPS with an API key. Optional vmagent setup forwards them to your monitoring stack.</p><Link to="/docs/monitoring">Set up metrics forwarding →</Link></div></article>
            <article><span className={styles.toolNumber}>02</span><div><h3>Guided installation</h3><p>The installer creates a service account, configures Lemonade and enables startup at boot. Rerun it to upgrade while keeping your settings and CA.</p><Link to="/docs/upgrades">Upgrade instructions →</Link></div></article>
          </div>
        </section>

        <section id="quickstart" className={styles.quickstart} aria-labelledby="quickstart-title">
          <div><p className={styles.eyebrow}>Guided setup</p><h2 id="quickstart-title">Install LemonGate.</h2><p>Install native Lemonade from your distro’s package, then run the guided installer on the same Linux server.</p><Link className={styles.textLink} to="/docs/getting-started">Follow the quick start →</Link></div>
          <div className={styles.installPanel}>
            <div className={styles.installHeading}><span>Install or upgrade</span><button type="button" onClick={copyInstaller} aria-label="Copy install or upgrade command">{copied ? 'Copied ✓' : 'Copy command'}</button></div>
            <pre><code>{installer}</code></pre>
            <p className={styles.copyStatus} role="status">{copyFailed ? 'Clipboard unavailable. Select and copy the command above.' : copied ? 'Command copied. Run it on your Lemonade server.' : 'Native Linux · systemd · sudo access'}</p>
            <p>Rootless Podman by default. Binary bundle fallback.<br/>Your credentials and CA stay on your server.</p>
          </div>
        </section>
      </main>
    </Layout>
  );
}
