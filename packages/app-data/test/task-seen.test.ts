import { describe, expect, it } from 'vitest';
import { seenMark } from '#src/task-seen.ts';

describe('seenMark', () => {
  it('marks an ended task once even with nothing unread', () => {
    expect(seenMark({ unread: 0, ended: true, newest: 5, told: 0 })).toBe('mark');
    expect(seenMark({ unread: 0, ended: true, newest: 5, told: 5 })).toBe('none');
  });
  it('skips an open task with nothing unread', () => {
    expect(seenMark({ unread: 0, ended: false, newest: 5, told: 0 })).toBe('skip');
  });
  it('marks unread and each newer comment', () => {
    expect(seenMark({ unread: 2, ended: false, newest: 5, told: 0 })).toBe('mark');
    expect(seenMark({ unread: 0, ended: false, newest: 6, told: 5 })).toBe('mark');
  });
});
