import { expect, it } from 'vitest';
import type { ChatRow } from '@handline/app-core/chat';
import { replyFields, rowOf } from '#src/chat/reply.ts';

it('sends a reply under the message or the transcript reply it answers, and a command under none', () => {
  expect(replyFields({ kind: 'message', id: 7, text: 'a' }, 'yes')).toEqual({ parent: 7 });
  expect(replyFields({ kind: 'item', id: 7, text: 'a' }, 'yes')).toEqual({ parent_item: 7 });
  expect(replyFields({ kind: 'message', id: 7, text: 'a' }, '!ls')).toEqual({});
  expect(replyFields(null, 'yes')).toEqual({});
});

it('finds the row of what a message answers, also inside a turn folded into steps', () => {
  const rows = [
    { id: 'T1', events: [] },
    { kind: 'message', id: 5 },
    { kind: 'record', id: 9, items: [{ id: 5 }, { id: 6 }] },
    { kind: 'item', id: 8, item: { id: 8 } },
  ] as unknown as ChatRow[];
  expect(rowOf(rows, { kind: 'message', id: 5 })).toBe(1);
  expect(rowOf(rows, { kind: 'item', id: 6 })).toBe(2);
  expect(rowOf(rows, { kind: 'item', id: 8 })).toBe(3);
  expect(rowOf(rows, { kind: 'message', id: 99 })).toBe(-1);
});
