import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Task } from '@handline/client';
import { askedByViewer, foundersTurn, turnChain } from '#src/turns.ts';

const turn = (agent: string) =>
  ({ agent, ask: '', by: '', since: '', on_pass: null, evidence: null }) as NonNullable<Task['turns']>[number];

test('the chain reads from the top turn down to the owner, the founder by role', () => {
  const t = { to: 'handline.ui', state: 'doing', acting: 'human', turns: [turn('handline'), turn('human')] };
  assert.equal(turnChain(t, 'ron'), 'You ← handline ← handline.ui'); // local-ref-ok
  assert.equal(foundersTurn(t, 'ron'), true);
});

test('no turns: no chain, and the founder as owner has no turn to give back', () => {
  const t = { to: 'human', state: 'doing', acting: 'human', turns: [] };
  assert.equal(turnChain(t, 'ron'), '');
  assert.equal(foundersTurn(t, 'ron'), false);
});

test("a request is the viewer's by the person it is from, and every request is on a board of one", () => {
  const shared = { me: 'p1', alone: false };
  assert.equal(askedByViewer({ my_request: true, requested_by: 'p1' }, shared), true);
  assert.equal(askedByViewer({ my_request: true, requested_by: 'p2' }, shared), false);
  assert.equal(askedByViewer({ my_request: true, requested_by: null }, shared), false);
  assert.equal(askedByViewer({ my_request: true, requested_by: null }, { me: 'p1', alone: true }), true);
  assert.equal(askedByViewer({ my_request: false, requested_by: null }, { me: 'p1', alone: true }), false);
});
