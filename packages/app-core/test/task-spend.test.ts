import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spendShares, taskCostText, usdText } from '#src/task-spend.ts';

test("a task's cost says it is at list prices, so it does not read as a bill", () => {
  assert.equal(taskCostText({ usd: 6.84 }), '$6.84 at list prices');
  assert.equal(taskCostText({ usd: 120 }), '$120 at list prices');
});

test('tokens at no known price are named beside the dollars, never as a zero', () => {
  const unpriced_tokens = { input: 900_000, output: 300_000, cache_read: 0, cache_write: 0 };
  assert.equal(taskCostText({ usd: 3.4, unpriced_tokens }), '$3.40 at list prices · includes 1.2M tokens at unknown price');
  assert.equal(taskCostText({ usd: 0, unpriced_tokens }), '1.2M tokens at unknown price');
  assert.equal(taskCostText({ usd: 3.4, unpriced_tokens: { ...unpriced_tokens, input: 0, output: 0 } }), '$3.40 at list prices');
});

test('an amount under half a cent is not shown as zero', () => {
  assert.equal(usdText(0.004), 'under $0.01');
  assert.equal(usdText(0.005), '$0.01');
  assert.equal(usdText(0), '$0.00');
});

test('the breakdown is largest first, by name among equals, each with its share of the whole', () => {
  assert.deepEqual(spendShares({ 'grp.two': 1, 'grp.one': 3, 'grp.b': 1 }), [
    { key: 'grp.one', usd: 3, share: 0.6 },
    { key: 'grp.b', usd: 1, share: 0.2 },
    { key: 'grp.two', usd: 1, share: 0.2 },
  ]);
  assert.deepEqual(spendShares({}), []);
  assert.deepEqual(spendShares({ a: 0 }), [{ key: 'a', usd: 0, share: 0 }]);
});
