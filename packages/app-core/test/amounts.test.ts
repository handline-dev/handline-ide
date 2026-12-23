import { test } from 'node:test';
import assert from 'node:assert/strict';
import { bytesText, usd } from '#src/amounts.ts';

test('dollars read in cents under 100 and whole from there', () => {
  assert.equal(usd(3.28), '$3.28');
  assert.equal(usd(0), '$0.00');
  assert.equal(usd(99.99), '$99.99');
  assert.equal(usd(1234.4), '$1,234');
});

test('bytes read in the unit that keeps the figure short', () => {
  assert.equal(bytesText(257), '257 B');
  assert.equal(bytesText(1536), '1.5 KB');
  assert.equal(bytesText(420 * 2 ** 20), '420 MB');
  assert.equal(bytesText(5 * 2 ** 30), '5.0 GB');
  assert.equal(bytesText(3.6 * 2 ** 30), '3.6 GB');
  assert.equal(bytesText(12 * 2 ** 30), '12 GB');
});
