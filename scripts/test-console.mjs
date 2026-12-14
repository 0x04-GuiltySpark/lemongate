// Built-in assertions only; no browser framework or third-party dependencies.
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
const source = await readFile(new URL('../internal/adapter/session/console.js', import.meta.url), 'utf8');
const { presets, requestSpec, destructiveRequest, readResponse, referenceRoutes, referencePaths, matchingReference } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`);
const origin = 'https://gateway.test:8443';
// Presets must reach the native alias/schema contracts without adding credentials.
const aliasPresets = presets.filter(item => item.path.startsWith('/internal/aliases'));
assert.deepEqual(aliasPresets.map(item => [item.method, item.path]), [
  ['GET', '/internal/aliases'], ['POST', '/internal/aliases'], ['DELETE', '/internal/aliases/ALIAS_NAME'],
]);
for (const preset of aliasPresets) {
  const request = requestSpec(origin, preset.method, preset.path, preset.body ? JSON.stringify(preset.body) : '');
  if (preset.method === 'POST') {
    assert.deepEqual(JSON.parse(request.body), { alias: 'ALIAS_NAME', target: 'MODEL_NAME' });
  } else assert.equal(request.body, undefined);
  assert.equal(destructiveRequest(request.method, request.path), preset.method === 'DELETE');
}
const schemas = presets.filter(item => item.path.startsWith('/internal/routes'));
assert.equal(schemas.length, 2);
assert(schemas.some(item => item.path === '/internal/routes'));
assert(schemas.some(item => item.path === '/internal/routes?id=internal.aliases_create'));
for (const preset of schemas) {
  const request = requestSpec(origin, preset.method, preset.path, '');
  assert.equal(request.method, 'GET');
  assert.equal(request.body, undefined);
}
for (const path of ['https://evil.test/v1/models', '//evil.test/v1/models', '/auth/logout', '/_lemongate/ca.crt', '/v1/../auth/logout', '/v1/%2e%2e/auth/logout', '/v1/%252e%252e/auth/logout', '/v1/foo%0d%0abar', '/v1/%2F%2Fevil', '/v1/\\evil', '/v1/models#fragment', '/v1/models?api_key=secret', '/v1/models?token=secret']) {
  assert.throws(() => requestSpec(origin, 'POST', path, '{}'), undefined, path);
}
assert.equal(requestSpec(origin, 'GET', '/api/tags', '').path, '/api/tags');
assert.equal(requestSpec(origin, 'GET', '/v1/models?show_all=true', 'not JSON').body, undefined);
assert.equal(requestSpec(origin, 'POST', '/api/v1/audio/speech', '{"voice":"bm_george"}').body, '{"voice":"bm_george"}');
assert.throws(() => requestSpec(origin, 'TRACE', '/v1/models', '{}'));
assert.throws(() => requestSpec(origin, 'POST', '/internal/pin', '{invalid}'));
assert.throws(() => requestSpec(origin, 'POST', '/v1/chat/completions', '{"stream":true}'));
assert.throws(() => requestSpec(origin, 'POST', '/v1/audio/speech', '{"stream_format":"audio"}'));
assert.throws(() => requestSpec(origin, 'POST', '/internal/pin', JSON.stringify({ value: 'a'.repeat(1024 * 1024) })));
assert.equal(destructiveRequest('POST', '/internal/pin'), false);
for (const [method, path] of [['DELETE', '/v1/models/x'], ['POST', '/internal/shutdown'], ['POST', '/v1/unload'], ['POST', '/v1/delete'], ['POST', '/internal/cleanup-cache']]) assert.equal(destructiveRequest(method, path), true);
// Runtime metadata cannot change requests, bypass path validation or inject patterns.
const routes = referenceRoutes([
  { id: 'internal.aliases_create', methods: ['POST'], paths: ['aliases'], prefixes: 'Internal' },
  { id: 'lemonade.options', methods: ['GET'], paths: ['models/{model}/options'], prefixes: 'Quad' },
  { id: 'metrics', methods: ['GET'], paths: ['/metrics'], prefixes: 'Root' },
  { id: 'literal', methods: ['GET'], paths: ['models/a.b'], prefixes: 'Quad' },
]);
assert.equal(matchingReference(routes, 'POST', '/internal/aliases?unused=1').id, 'internal.aliases_create');
assert.equal(matchingReference(routes, 'GET', '/api/v1/models/example/options').id, 'lemonade.options');
assert.equal(matchingReference(routes, 'GET', '/v0/models/example/options').id, 'lemonade.options');
assert.equal(matchingReference(routes, 'GET', '/metrics').id, 'metrics');
assert.equal(matchingReference(routes, 'GET', '/v1/models/a.b').id, 'literal');
for (const path of ['/v1/models/axb', '/v1/models//options', '/v1/models/example/options/extra']) assert.equal(matchingReference(routes, 'GET', path), undefined);
assert.equal(matchingReference(routes, 'DELETE', '/internal/aliases'), undefined);
assert.deepEqual(referencePaths(routes[0]), ['/internal/aliases']);
for (const invalid of [{}, [null], [routes[0], routes[0]], [{ ...routes[0], methods: ['TRACE'] }], [{ ...routes[0], paths: ['x'.repeat(2049)] }], [{ ...routes[0], prefixes: 'https://evil.test' }], Array(1001).fill(routes[0])]) assert.throws(() => referenceRoutes(invalid));
assert.deepEqual(referenceRoutes([]), []);
const signal = new AbortController().signal;
const json = await readResponse(new Response('{"error":{"message":"Unknown option"}}', { status: 400, headers: { 'Content-Type': 'application/json' } }), signal);
assert.equal(json.text, '{\n  "error": {\n    "message": "Unknown option"\n  }\n}');
assert.equal(json.binary, false);
const audio = await readResponse(new Response(new Uint8Array([82, 73, 70, 70]), { headers: { 'Content-Type': 'audio/wav' } }), signal);
assert.equal(audio.audio, true);
assert.equal(audio.blob.size, 4);
const html = await readResponse(new Response('<script>untrusted()</script>', { headers: { 'Content-Type': 'text/html' } }), signal);
assert.equal(html.text, '<script>untrusted()</script>');
let cancelled = false;
const excessive = new Response(new ReadableStream({ start(controller) { controller.enqueue(new Uint8Array(2 * 1024 * 1024 + 1)); }, cancel() { cancelled = true; } }), { headers: { 'Content-Type': 'application/json' } });
await assert.rejects(readResponse(excessive, signal), /console limit/);
assert.equal(cancelled, true);
await assert.rejects(readResponse(new Response('x', { headers: { 'Content-Length': '1000000000' } }), signal), /console limit/);
await assert.rejects(readResponse(new Response('data: {}', { headers: { 'Content-Type': 'text/event-stream' } }), signal), /Streaming/);
const stopped = new AbortController();
stopped.abort();
await assert.rejects(readResponse(new Response('body'), stopped.signal), { name: 'AbortError' });
console.log('PASS reference catalogue/matching, alias/schema presets, console URL/method/body guards, destructive confirmation classification, JSON/audio handling, byte limits, streaming rejection and cancellation');
