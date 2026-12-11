// Built-in assertions only; no browser framework or third-party dependencies.
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
const source = await readFile(new URL('../internal/adapter/session/console.js', import.meta.url), 'utf8');
const { requestSpec, destructiveRequest, readResponse } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`);
const origin = 'https://gateway.test:8443';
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
console.log('PASS console URL/method/body guards, destructive confirmation classification, JSON/audio handling, byte limits, streaming rejection and cancellation');
