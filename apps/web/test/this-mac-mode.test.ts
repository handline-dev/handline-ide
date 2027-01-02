import { assert, test } from 'vitest';
import { modeAskOf, standbyCountLine } from '#src/settings/modeWords.ts';

const names: Record<string, string> = { air: 'MacBook Air', studio: 'Studio' };
const device = (id: string) => names[id] ?? id;

test('the bottom bar counts the waiting tasks', () => {
  assert.equal(standbyCountLine(1), '1 task waits · on Standby');
  assert.equal(standbyCountLine(3), '3 tasks wait · on Standby');
});

const ask = (to: (string | null)[], working: string[] = [], stay: string[] = []) =>
  modeAskOf({
    moves: to.map((node, i) => ({ agent: `a${i}`, to: node })),
    working: (key) => working.includes(key),
    device,
    stay: { names: stay, on: 'Mac mini' },
  });

test('nobody with anywhere to go asks nothing', () => {
  assert.equal(ask([]), null);
  assert.equal(ask([null, null]), null);
});

test('the question counts who moves, who is in a turn and who stays', () => {
  const one = ask(['air', 'air', 'air', null], ['a0', 'a1'], ['docs']);
  assert.equal(one?.title, 'Move 3 agents to MacBook Air?');
  assert.deepEqual(one?.bullets, [
    '2 are in a turn. Move now stops them with a handoff',
    '1 idle one moves at once',
    'docs stays, Mac mini is picked for it',
    'Edits not committed come along when possible',
  ]);
  assert.deepEqual([one?.moves.length, one?.turns], [3, 2]);
});

test('several destinations are counted in the first bullet', () => {
  const several = ask(['air', 'studio', 'air']);
  assert.equal(several?.title, 'Move 3 agents?');
  assert.deepEqual(several?.bullets.slice(0, 2), ['2 to MacBook Air, 1 to Studio', '3 idle ones move at once']);
});
