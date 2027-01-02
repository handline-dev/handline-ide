import { expect, test } from 'vitest';
import { pickAsks, switchAgain, switchName, switchSaid, switchStepsOf } from '#src/switch-words.ts';

const names = { model: (id: string) => `model ${id}`, tool: () => 'Codex' };

test('a switch is named by what changes', () => {
  expect(switchName({ effort: 'max' }, names)).toEqual('Max effort');
  expect(switchName({ model: 'sol', tool: 'codex' }, names)).toEqual('Codex, model sol');
  expect(switchName({ model: 'default' }, names)).toEqual('the default model');
});

test('a pick asks only with no turn and a conversation to hand off', () => {
  expect(pickAsks({ session_open: true, turn: false })).toEqual(true);
  expect(pickAsks({ session_open: true, turn: true })).toEqual(false);
  expect(pickAsks({ session_open: true, session_unprompted: true, turn: false })).toEqual(false);
  expect(pickAsks({ session_open: false, turn: false })).toEqual(false);
});

test('trying again writes what failed, none picked as a reset', () => {
  expect(switchAgain({ step: 'failed', since: '', model: 'opus', effort: 'default' })).toEqual([
    { key: 'model', value: 'opus' },
    { key: 'effort', reset: true },
  ]);
});

test('a switch is said with its step, none while it waits', () => {
  const said = (step: 'handoff' | 'waiting') => switchSaid({ step, since: '', effort: 'max' }, names);
  expect(said('handoff')).toEqual({ to: 'Max effort', says: 'writing its handoff', step: 1, steps: 3 });
  expect(said('waiting')).toEqual({ to: 'Max effort', says: null, step: null, steps: 0 });
});

test('a step passed over unseen is left out', () => {
  const words = (seen: string[]) => switchStepsOf({ step: 'handoff', to: 'opus', seen }).map((s) => s.words);
  expect(words([])).toEqual(['Write its handoff', 'Start on opus']);
  expect(words(['stopping'])).toEqual(['Stop its turn', 'Write its handoff', 'Start on opus']);
});
