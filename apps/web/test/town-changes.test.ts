import { expect, test } from 'vitest';
import type { OfficeChange, GroupChange } from '@handline/client';
import { historyOf, rowsOf, whatOf } from '#src/town/changes.ts';

const change = (id: number, c: Partial<OfficeChange> = {}): OfficeChange => ({
  id,
  version: id,
  by: 'a1',
  at: '2026-12-11T00:00:00Z',
  ops: [{ op: 'move', piece: 'p1', by: [1, 0] }],
  said: '',
  pieces: [{ id: 'p1', kind: 'sofa' }],
  undoes: null,
  undone_by: null,
  ...c,
});

test('a change is said by its first op and its piece, a removed one by the kind it was', () => {
  const said = (ops: OfficeChange['ops'], pieces = [{ id: 'p1', kind: 'board' }]) => whatOf(change(1, { ops, pieces }), []);
  expect(said([{ op: 'remove', piece: 'p1' }])).toBe('removed Board');
  expect(said([{ op: 'place', kind: 'plant', at: [1, 1] }])).toBe('placed Plant');
  expect(said([{ op: 'hang', piece: 'p1', pin: { kind: 'link', ref: 'https://www.example.com/a' } }])).toBe('hung “example.com” on Board');
  expect(said([{ op: 'move', piece: 'p1', by: [1, 0] }], [])).toBe('moved a piece');
  expect(
    said([
      { op: 'move', piece: 'p1', by: [1, 0] },
      { op: 'remove', piece: 'p1' },
      { op: 'move', piece: 'p1', by: [0, 1] },
    ]),
  ).toBe('moved Board and 1 more');
  expect(
    said([
      { op: 'place', kind: 'plant', at: [1, 1] },
      { op: 'place', kind: 'plant', at: [3, 1] },
    ]),
  ).toBe('placed Plant and 1 more');
  const link = (ref: string) => ({ op: 'hang' as const, pin: { kind: 'link' as const, ref } });
  expect(said([link('https://a.example'), link('https://b.example')])).toBe('hung “a.example” and 1 more');
});

test('an undo marks the change it took back, and its own undo makes that one stand again', () => {
  const first = change(1, { undone_by: 2 });
  const undo = change(2, { by: 'human', ops: [], undoes: 1 });
  expect(rowsOf([undo, first])).toEqual([{ change: first, undoneBy: 'human' }]);
  expect(whatOf(undo, [undo, first])).toBe('undid: moved Sofa');
  const redo = change(3, { ops: [], undoes: 2 });
  const again = { ...undo, undone_by: 3 };
  expect(rowsOf([redo, again, first])).toEqual([{ change: first, undo: 3 }]);
});

test("the history lists the office's changes and its groups' as one, newest first", () => {
  const group = (id: number, at: string): GroupChange => ({
    id,
    by: 'a1',
    at,
    op: 'move',
    what: 'moved ui to App',
    said: '',
    undoes: null,
    undone_by: null,
  });
  const all = historyOf(
    [change(1, { at: '2026-12-11T00:00:00Z' }), change(2, { at: '2026-12-13T00:00:00Z' })],
    [group(7, '2026-12-12T00:00:00Z')],
  );
  expect(all.map((e) => [e.of, e.row.change.id])).toEqual([
    ['office', 2],
    ['groups', 7],
    ['office', 1],
  ]);
  expect(all[1].what).toBe('moved ui to App');
});
