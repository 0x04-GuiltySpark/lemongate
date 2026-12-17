import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {spawnSync} from 'node:child_process';
const source = await readFile(new URL('../internal/adapter/session/connect.js', import.meta.url), 'utf8');
const {harnessGuides, certificateCommands, clientSetupCommand} = await import('data:text/javascript;base64,' + Buffer.from(source).toString('base64'));
const origin = 'https://gateway.test:9443';
const ca = "/tmp/a b'$(false)`false`/ca.crt";
const model = "model'$(false)";
const guides = harnessGuides(origin, model, ca);
assert.deepEqual(guides.map(g => g.id), ['opencode', 'hermes', 'dsh', 'pi', 'openclaw', 'paperclip']);
for (const g of guides) {
  assert(g.config.includes(g.id === 'opencode' ? origin : origin + '/v1'));
  if (['dsh', 'openclaw'].includes(g.id)) {
    assert.equal(g.environment, '');
    assert(g.caEnvironment.includes('NODE_EXTRA_CA_CERTS='));
    assert(!g.setup.includes('LEMONADE_API_KEY'));
  }
  if (g.id === 'hermes') {
    assert.equal(g.environment, '');
    assert.equal(g.setup, 'hermes model');
    assert(!g.config.includes('key_env:'));
    assert(g.config.includes('ssl_ca_cert:'));
  } else if (!['dsh', 'openclaw', 'paperclip'].includes(g.id)) assert(g.caEnvironment.includes('NODE_EXTRA_CA_CERTS=') && g.environment.includes('LEMONADE_API_KEY='));
  assert.equal(spawnSync('bash', ['-n'], {input: g.environment}).status, 0);
  assert(!g.config.includes('LEMONADE_ADMIN_API_KEY'));
  assert.equal(spawnSync('bash', ['-n'], {input: g.launch}).status, 0);
  assert(g.sources.length > 0);
}
const v1 = JSON.parse(harnessGuides(origin, model, ca, 'v1')[0].config);
assert.equal(v1.provider.lemonade.options.apiKey, '{env:LEMONADE_API_KEY}');
assert.equal(v1.provider.lemonade.options.baseURL, origin + '/v1');
const openCode = guides[0];
assert(openCode.setup.includes('opencode plugin add opencode-lemonade'));
assert(openCode.environment.includes('LEMONADE_HOST='));
assert(openCode.config.includes('Provider: lemonade'));
assert(openCode.config.includes(model));
for (const id of ['pi']) assert(JSON.parse(guides.find(g => g.id === id).config));
// Exercise actual shell quoting without launching any harness or running the
// literal substitution-looking path. Reading it back must preserve every byte.
const line = guides[0].caEnvironment;
const result = spawnSync('bash', ['-c', line + '\nprintf %s "$NODE_EXTRA_CA_CERTS"'], {encoding:'utf8'});
assert.equal(result.status, 0);
assert.equal(result.stdout, ca);
console.log('PASS six provider recipes, JSON, secret references and literal shell-path quoting');

const fingerprint = Array(32).fill('AB').join(':');
for (const tool of ['curl', 'wget']) {
 const commands = certificateCommands(origin, ca, fingerprint, tool);
 assert.equal(spawnSync('bash', ['-n'], {input: commands.download + '\n' + commands.verify}).status, 0);
 assert(commands.download.includes('/_lemongate/ca.crt'));
 assert(commands.verify.includes('ab'.repeat(32)));
 assert(!commands.verify.includes('curl ') && !commands.verify.includes('wget '));
}
assert.equal(certificateCommands(origin, ca, 'invalid metadata').verify, '');

for (const guide of guides) for (const tool of ['curl', 'wget']) {
 const command = clientSetupCommand(guide.id, ca, tool);
 assert(command.includes(tool + ' '));
 assert(!command.includes((tool === 'curl' ? 'wget' : 'curl') + ' '));
 assert(command.includes('--client') && command.includes(guide.id));
 assert(command.includes('python3 -') && command.includes('--ca-file'));
 assert(!command.includes('--insecure') && !command.includes('--fingerprint') && !command.includes('--origin'));
 assert.equal(spawnSync('bash', ['-n'], {input: command}).status, 0);
}
assert.equal(clientSetupCommand('pi', ''), '');
assert.equal(clientSetupCommand('unknown-client', ca), '');
