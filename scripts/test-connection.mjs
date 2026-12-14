import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {spawnSync} from 'node:child_process';
const source = await readFile(new URL('../internal/adapter/session/connect.js', import.meta.url), 'utf8');
const {harnessGuides} = await import('data:text/javascript;base64,' + Buffer.from(source).toString('base64'));
const origin = 'https://gateway.test:9443';
const ca = "/tmp/a b'$(false)`false`/ca.crt";
const model = "model'$(false)";
const guides = harnessGuides(origin, model, ca);
assert.deepEqual(guides.map(g => g.id), ['opencode', 'hermes', 'dsh', 'pi', 'openclaw']);
for (const g of guides) {
  assert(g.config.includes(origin + '/v1'));
  assert(!g.config.includes('LEMONADE_ADMIN_API_KEY'));
  assert.equal(spawnSync('bash', ['-n'], {input: g.launch}).status, 0);
  assert(g.sources.length > 0);
}
const v1 = JSON.parse(harnessGuides(origin, model, ca, 'v1')[0].config);
assert.equal(v1.provider.lemongate.options.apiKey, '{env:LEMONADE_API_KEY}');
assert.equal(v1.provider.lemongate.options.baseURL, origin + '/v1');
const openCode = JSON.parse(guides[0].config);
assert(openCode.providers.lemongate.models[model]);
assert.equal(openCode.providers.lemongate.env[0], 'LEMONADE_API_KEY');
for (const id of ['pi', 'openclaw']) assert(JSON.parse(guides.find(g => g.id === id).config));
// Exercise actual shell quoting without launching any harness or running the
// literal substitution-looking path. Reading it back must preserve every byte.
const line = guides[0].launch.split('\n')[0];
const result = spawnSync('bash', ['-c', line + '\nprintf %s "$NODE_EXTRA_CA_CERTS"'], {encoding:'utf8'});
assert.equal(result.status, 0);
assert.equal(result.stdout, ca);
console.log('PASS five provider recipes, JSON, secret references and literal shell-path quoting');
