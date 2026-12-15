import type { TaskDetail } from '@handline/client';
import { expect, it } from 'vitest';
import { othersTurn, turnReply } from '#src/tools/TaskTurn.ts';

const ask = 'Bell: how should each pause show?\nA) One line per pause\nB. One line per agent';

it('the turn as what the box answers: its question, by whoever asked, marked as the turn', () => {
  const t = {
    comments: [],
    turns: [{ agent: 'human', ask, by: 'handline.arch', since: new Date().toISOString() }],
  } as unknown as TaskDetail;
  expect(turnReply(t)).toEqual({ author: 'handline.arch', text: ask, turn: true });
  expect(turnReply({ comments: [], turns: [] } as unknown as TaskDetail)).toBeNull();
});

it("another person's turn is theirs; yours, an agent's and a closed task's are none", () => {
  const t = (over: object) => ({ state: 'doing', turns: [{ agent: 'p2' }], ...over }) as unknown as TaskDetail;
  expect(othersTurn(t({}), 'p1')).toBe('p2');
  expect(othersTurn(t({}), 'p2')).toBeNull();
  expect(othersTurn(t({ state: 'done' }), 'p1')).toBeNull();
  expect(othersTurn(t({ turns: [{ agent: 'a2' }] }), 'p1')).toBeNull();
  expect(othersTurn(t({ turns: [] }), 'p1')).toBeNull();
});
