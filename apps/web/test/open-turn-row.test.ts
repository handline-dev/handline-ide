import type { ActivityItem } from '@handline/app-core/tasks';
import { activityOf } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import { expect, it } from 'vitest';
import { withOpenTurn } from '#src/tools/TaskTurn.ts';

const me = 'human';
const nameOf = (k: string) => k;
const turns = [{ agent: me, by: 'town', ask: 'Which one?', comment: 7, since: '2026-12-08T13:20:00Z' }] as TaskDetail['turns'];
const earlier: ActivityItem = { kind: 'comment', at: '2026-12-08T13:00:00Z', who: 'town', line: '', note: 'hi', comment: 6, edited: false };

it('a turn whose comment the lists do not have yet still draws its row, once, at the time it was passed', () => {
  const { items, open } = withOpenTurn([earlier], { turns }, { me, nameOf });
  expect(items).toHaveLength(2);
  expect(items.filter((i) => i === open)).toHaveLength(1);
  expect(open).toMatchObject({ at: '2026-12-08T13:20:00Z', note: 'Which one?', line: 'town asked you', turn: 'push' });
});

it('once the comment comes, the turn is drawn on it and nothing stands in', () => {
  const listed = activityOf({
    comments: [{ id: 7, author: 'town', text: 'Which one?', at: '2026-12-08T13:20:00Z' }] as TaskDetail['comments'],
    timeline: [
      { kind: 'turn', turn: 'push', who: 'town → human', comment: 7, at: '2026-12-08T13:20:00Z', text: '' },
    ] as TaskDetail['timeline'],
    me,
    nameOf,
  });
  const { items, open } = withOpenTurn(listed, { turns }, { me, nameOf });
  expect(items).toHaveLength(1);
  expect(open).toBe(items[0]);
  expect(open?.kind).toBe('comment');
});

it('a comment that came before its push event carries the turn, with no stand-in', () => {
  const said: ActivityItem = {
    kind: 'comment',
    at: '2026-12-08T13:20:00Z',
    who: 'town',
    line: '',
    note: 'Which one?',
    comment: 7,
    edited: false,
  };
  const { items, open } = withOpenTurn([earlier, said], { turns }, { me, nameOf });
  expect(items).toHaveLength(2);
  expect(open).toBe(said);
});
