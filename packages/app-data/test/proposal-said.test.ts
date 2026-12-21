import type { Proposal } from '@handline/client';
import { expect, it } from 'vitest';
import { proposalSaid } from '#src/index.ts';

const said = (p: object) => proposalSaid(p as Proposal, (text) => text.replaceAll('\n', ' '));

it('an answered proposal says the answer and the words that went with it', () => {
  expect(said({ state: 'approved' })).toEqual({ mark: 'ok', line: 'Allowed' });
  expect(said({ state: 'rejected', note: 'Not now\nAsk again' })).toEqual({ mark: 'denied', line: 'Denied · Not now Ask again' });
  expect(said({ state: 'open' })).toBeNull();
});

it('a command that ran says its result alone', () => {
  expect(said({ state: 'approved', note: 'Go on', run: { state: 'done' } })?.line).toBe('Ran · succeeded');
});
