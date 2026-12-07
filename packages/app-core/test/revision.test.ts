import { test } from 'node:test';
import assert from 'node:assert/strict';
import { changedSince, plainText, quoteState, revisionChains } from '#src/revision.ts';

test('a block is changed when it has a line the earlier text lacks', () => {
  const changed = changedSince('Ship now?\n- the sound is off\n');
  assert.equal(changed('Ship now?'), false);
  assert.equal(changed('  - the sound is off  \n\n'), false);
  assert.equal(changed('- the sound is on'), true);
  assert.equal(changed('\n  \n'), false);
});

test('plain text drops quote, list and emphasis marks', () => {
  assert.equal(plainText('> **the sound** is\n>  a `setting`'), 'the sound is a setting');
  assert.equal(plainText('- see [the doc](http://x)'), 'see the doc');
});

const chain = [
  { at: '2026-01-01T00:00:00Z', text: 'Ship now?\nI recommend now: the sound is a setting.' },
  { at: '2026-01-03T00:00:00Z', text: 'Ship now?\nI recommend after the fix.' },
];

test('a quote is changed or unchanged only once its source has a later version', () => {
  assert.equal(quoteState('> the sound is a setting', '2026-01-02T00:00:00Z', [chain]), 'changed');
  assert.equal(quoteState('> Ship now?', '2026-01-02T00:00:00Z', [chain]), 'unchanged');
  assert.equal(quoteState('> the sound is a setting', '2026-01-02T00:00:00Z', [chain.slice(0, 1)]), null);
  assert.equal(quoteState('> not in any text', '2026-01-02T00:00:00Z', [chain]), null);
  // Written after the revision, the quote is taken from the newest version: no later one yet.
  assert.equal(quoteState('> after the fix', '2026-01-04T00:00:00Z', [chain]), null);
});

test('revisions chain from the comment they start at', () => {
  const chains = revisionChains([
    { id: 1, at: 'a', text: 'one' },
    { id: 2, at: 'b', text: 'remark' },
    { id: 3, at: 'c', text: 'one again', revises: 1 },
    { id: 4, at: 'd', text: 'one thrice', revises: 3 },
  ]);
  assert.deepEqual(
    chains.map((c) => c.map((v) => v.text)),
    [['one', 'one again', 'one thrice'], ['remark']],
  );
});
