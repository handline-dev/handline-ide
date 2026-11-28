import { describe, expect, it } from 'vitest';
import { alongsideMark } from '#src/chat/agent/AlongsideStrip.tsx';
import { STATE } from '#src/ui/taskLook.tsx';

const task = { block_reason: null, hold_reason: null };

describe('the working-alongside row mark', () => {
  it('turns with its clock only while the task is doing', () => {
    expect(alongsideMark({ ...task, state: 'doing' }).working).toBe(true);
  });
  it('shows the hand, and no clock, for a task whose turn is the founder’s', () => {
    const m = alongsideMark({ ...task, state: 'queued', waiting: { on: 'founder' } });
    expect(m.working).toBe(false);
    expect(m.s).toBe(STATE.waiting);
  });
});
