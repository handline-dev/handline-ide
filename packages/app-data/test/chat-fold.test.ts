import { describe, expect, it } from 'vitest';
import type { ChatRow } from '@handline/app-core/chat';
import { earlierTasks } from '#src/chat-fold.ts';

const card = (id: string, kind: 'start' | 'handoff'): ChatRow => ({ id, events: [{ key: id, kind, id, title: '', detail: '' }] });
const line = { kind: 'message', id: 'm' } as unknown as ChatRow;

describe('earlierTasks', () => {
  it('starts at the last task given and counts the tasks given before it', () => {
    expect(earlierTasks([card('T1', 'start'), line, card('T1', 'handoff'), card('T2', 'start'), line, card('T3', 'start'), line])).toEqual({
      from: 5,
      count: 2,
    });
  });
  it('folds nothing with one task or none', () => {
    expect(earlierTasks([line, card('T3', 'start'), line])).toBeNull();
    expect(earlierTasks([line, card('T3', 'handoff')])).toBeNull();
  });
});
