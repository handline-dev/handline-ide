import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CHEER_MS, cheersOf, finishedWork } from '#src/town/cheers.ts';
import { lookNow, pickLook } from '#src/town/look.ts';
import { founderPose } from '#src/town/poses.ts';
import { OWN } from '#src/town/sheet.ts';

describe('a finished task', () => {
  const now = Date.parse('2030-05-06T15:00:00Z');
  const ago = (s: number) => new Date(now - s * 1000).toISOString();
  const task = (state: string, doneAgo: number | null, to = 'web') => ({ to, state, done: doneAgo === null ? null : ago(doneAgo) });

  it('is cheered for when it was just done by an agent', () => {
    expect(finishedWork(task('done', 2), now, now - 10_000)).toBe(true);
  });
  it('is not when it is not done, has nobody, or was done a while ago or before the screen opened', () => {
    expect(finishedWork(task('doing', 2), now)).toBe(false);
    expect(finishedWork(task('done', null), now)).toBe(false);
    expect(finishedWork(task('done', 2, ''), now)).toBe(false);
    expect(finishedWork(task('done', 61), now)).toBe(false);
    expect(finishedWork(task('done', 30), now, now - 10_000)).toBe(false);
    // The daemon's clock a little behind this screen's.
    expect(finishedWork(task('done', 13), now, now - 10_000)).toBe(true);
  });
});

describe('the cheers of an office', () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it('cheers for CHEER_MS, and a second finish starts the cheer over', () => {
    let at = 1000;
    const cheers = cheersOf(() => at);
    const heard = vi.fn();
    cheers.subscribe(heard);
    cheers.cheer('web');
    expect(cheers.get().get('web')).toBe(1000);
    at += CHEER_MS - 500;
    vi.advanceTimersByTime(CHEER_MS - 500);
    cheers.cheer('web');
    expect(cheers.get().get('web')).toBe(at);
    vi.advanceTimersByTime(CHEER_MS - 1);
    expect(cheers.get().has('web')).toBe(true);
    vi.advanceTimersByTime(1);
    expect(cheers.get().size).toBe(0);
    expect(heard).toHaveBeenCalledTimes(3);
  });
  it('stops every cheer when the office goes', () => {
    const cheers = cheersOf();
    cheers.cheer('web');
    cheers.cheer('api');
    cheers.stop();
    expect(cheers.get().size).toBe(0);
    vi.advanceTimersByTime(CHEER_MS);
    expect(cheers.get().size).toBe(0);
  });
});

describe("the founder's look", () => {
  const hood = { head: 'hood', top: 'red', bottom: 'tan' };
  afterEach(() => pickLook(OWN));

  it("is drawn from its own sheet, or from the agents' as they walk, seen from the same side", () => {
    expect(founderPose(OWN, 'right', 1)).toMatchObject({ sheet: { url: expect.stringMatching(/founder\.png$/) }, col: 7, flip: true });
    expect(founderPose(hood, 'right', 1)).toMatchObject({ sheet: { url: expect.stringMatching(/walk-side\.png$/) }, col: 1, flip: false });
  });
  it('is kept on this device, and a pick that is no look is its own', async () => {
    pickLook(hood);
    expect(lookNow()).toEqual(hood);
    expect(localStorage.getItem('web:town.look')).toBe('"hood/red/tan"');
    pickLook(OWN);
    expect(localStorage.getItem('web:town.look')).toBeNull();
    for (const kept of ['3', '"hood/red"', '"nobody/red/tan"', '"hood/toString/tan"']) {
      localStorage.setItem('web:town.look', kept);
      vi.resetModules();
      expect((await import('#src/town/look.ts')).lookNow()).toEqual(OWN);
    }
    for (const [kept, kind] of [
      ['"hood/red/tan/hoodie"', 'hoodie'],
      ['"hood/red/tan/cape"', undefined],
    ] as const) {
      localStorage.setItem('web:town.look', kept);
      vi.resetModules();
      expect((await import('#src/town/look.ts')).lookNow()).toEqual({ head: 'hood', top: 'red', bottom: 'tan', ...(kind && { kind }) });
    }
  });
});
