const assert = require('node:assert/strict');
const test = require('node:test');
const { launchAuthHeadersForCDP } = require('../assets/runner_shared.cjs');

const sample = { 'X-Local-Test-Key': 'fixture-value' };

test('reuses the configured credential for the same unified CDP service', () => {
  const base = 'http://127.0.0.1:19876';
  assert.deepEqual(launchAuthHeadersForCDP(base, base, sample), sample);
  assert.deepEqual(launchAuthHeadersForCDP(base, 'ws://127.0.0.1:19876/devtools/browser/fixture', sample), sample);
  assert.deepEqual(launchAuthHeadersForCDP(base, base, {}), {});
});

test('does not forward the launch credential to another browser debug port', () => {
  const base = 'http://127.0.0.1:19876';
  assert.deepEqual(launchAuthHeadersForCDP(base, 'http://127.0.0.1:19877', sample), {});
});

test('keeps the transport and server of an authenticated remote service', () => {
  const base = 'https://example.test:19876/';
  assert.deepEqual(launchAuthHeadersForCDP(base, 'wss://example.test:19876/devtools/browser/fixture', sample), sample);
  assert.deepEqual(launchAuthHeadersForCDP(base, 'http://example.test:19876', sample), {});
});
