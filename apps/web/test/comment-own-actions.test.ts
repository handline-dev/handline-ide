import { expect, it } from 'vitest';
import { ownComment } from '#src/tools/TaskEvents.tsx';

it("only the founder's own comment can be edited or deleted", () => {
  expect(ownComment({ comment: 7 }, { mine: true, task: 1 })).toEqual({ task: 1, comment: 7, deletable: true });
  expect(ownComment({ comment: 7 }, { mine: false, task: 1 })).toBeNull();
});

it('a comment that passed a turn can be edited, not deleted', () =>
  expect(ownComment({ comment: 7, turn: 'push' }, { mine: true, task: 1 })?.deletable).toBe(false));
