const repository = 'https://github.com/Streaming-Tech/lemongate';
const baseUrl = '/lemongate/';

/** @type {import('@docusaurus/types').Config} */
module.exports = {
  title: 'LemonGate',
  tagline: 'HTTPS and browser login for Lemonade Server',
  favicon: 'img/lemongate.png',
  url: 'https://Streaming-Tech.github.io',
  baseUrl,
  trailingSlash: true,
  organizationName: 'Streaming-Tech',
  projectName: 'lemongate',
  onBrokenLinks: 'throw',
  onBrokenAnchors: 'throw',
  i18n: {defaultLocale: 'en', locales: ['en']},
  markdown: {
    format: 'md',
    hooks: {onBrokenMarkdownLinks: 'throw'},
  },
  presets: [['classic', {
    docs: {
      path: '../docs',
      sidebarPath: './sidebars.js',
      routeBasePath: 'docs',
      exclude: ['screenshots/**'],
      editUrl: ({docPath}) => `${repository}/edit/master/docs/${docPath}`,
    },
    blog: false,
    theme: {customCss: './src/css/custom.css'},
  }]],
  themeConfig: {
    image: 'img/lemongate.png',
    colorMode: {defaultMode: 'dark', respectPrefersColorScheme: true},
    navbar: {
      title: 'LemonGate',
      logo: {alt: 'LemonGate lemon and shield', src: 'img/lemongate.png', width: 32, height: 35},
      items: [
        {to: '/#features', label: 'Features', position: 'left', activeBaseRegex: `^${baseUrl}$`},
        {type: 'docSidebar', sidebarId: 'guides', label: 'Documentation', position: 'left'},
        {href: `${repository}/releases/latest`, label: 'Releases', position: 'right'},
        {href: repository, label: 'GitHub', position: 'right'},
      ],
    },
    footer: {
      style: 'dark',
      links: [
        {title: 'Setup', items: [{label: 'Quick start', to: '/docs/getting-started'}, {label: 'Manual installation', to: '/docs/install'}, {label: 'Upgrade & recovery', to: '/docs/upgrades'}]},
        {title: 'Usage', items: [{label: 'Connect a harness', to: '/docs/trust'}, {label: 'API Console', to: '/docs/api-console'}, {label: 'Metrics forwarding', to: '/docs/monitoring'}]},
        {title: 'Open source', items: [{label: 'GitHub', href: repository}, {label: 'Report an issue', href: `${repository}/issues`}, {label: 'Lemonade Server', href: 'https://github.com/lemonade-sdk/lemonade'}]},
      ],
      copyright: 'LemonGate · A StreamingTech open-source project. Built for native Lemonade Server.',
    },
    prism: {additionalLanguages: ['bash', 'json', 'yaml', 'python']},
  },
};
