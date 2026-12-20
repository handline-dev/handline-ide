import { test } from 'node:test';
import assert from 'node:assert/strict';
import { BINDING, choose, selectOf, takeSelects, WORLD } from '#src/web-paint/select.ts';

test("a dropdown's word is read by allowlist; anything malformed opens nothing", () => {
  const payload = JSON.stringify({
    x: 10,
    y: 20,
    width: 120,
    height: 19,
    selected: 1,
    options: [
      { label: 'one', disabled: false, group: '' },
      { label: 'two', group: 'G', extra: 'x' },
      { label: 7, disabled: true },
    ],
    more: 'dropped',
  });
  assert.deepEqual(selectOf('t', payload), {
    kind: 'select',
    tab: 't',
    box: { x: 10, y: 20, width: 120, height: 19 },
    options: [
      { label: 'one', disabled: false, group: '' },
      { label: 'two', disabled: false, group: 'G' },
      { label: '7', disabled: true, group: '' },
    ],
    selected: 1,
  });
  assert.equal(selectOf('t', 'not json'), null);
  assert.equal(selectOf('t', JSON.stringify({ x: 1 })), null);
  assert.equal(selectOf('t', 'null'), null);
  const odd = selectOf('t', JSON.stringify({ x: 'a', y: Infinity, options: [], selected: 1.5 }));
  assert.deepEqual([odd?.box, odd?.selected], [{ x: 0, y: 0, width: 0, height: 0 }, -1]);
  const many = selectOf('t', JSON.stringify({ options: Array.from({ length: 3000 }, () => ({ label: 'x'.repeat(900) })) }));
  assert.deepEqual([many?.options.length, many?.options[0].label.length], [2000, 500]);
});

test('the page is readied with its binding in the world the script runs in, and a choice goes to the world it came from', async () => {
  const sent: [string, object | undefined][] = [];
  const dbg = { sendCommand: async (method: string, params?: object) => void sent.push([method, params]) };
  await takeSelects(dbg);
  await choose(dbg, 7, 2);
  await choose(dbg, 7, null);
  assert.deepEqual(
    sent.map(([m]) => m),
    ['Runtime.enable', 'Runtime.addBinding', 'Page.addScriptToEvaluateOnNewDocument', 'Runtime.evaluate', 'Runtime.evaluate'],
  );
  assert.deepEqual(sent[1][1], { name: BINDING, executionContextName: WORLD });
  assert.equal((sent[2][1] as { worldName: string }).worldName, WORLD);
  assert.deepEqual(sent[3][1], { expression: 'globalThis.handlineChoose(2)', contextId: 7 });
  assert.deepEqual(sent[4][1], { expression: 'globalThis.handlineChoose(null)', contextId: 7 });
});
