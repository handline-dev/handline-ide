import { afterEach, describe, expect, it, vi } from 'vitest';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';
import { soonOf } from '#src/town/gl.ts';

describe('one frame for the town', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('takes every step asked for in one animation frame, a step asked for during it in the next, and none cancelled', () => {
    const frames: FrameRequestCallback[] = [];
    vi.stubGlobal('requestAnimationFrame', (f: FrameRequestCallback) => frames.push(f));
    const seen: string[] = [];
    requestFrame(() => seen.push('a'));
    const b = requestFrame(() => seen.push('b'));
    requestFrame(() => {
      seen.push('c');
      requestFrame(() => seen.push('again'));
    });
    cancelFrame(b);
    expect(frames).toHaveLength(1);
    frames.shift()!(16);
    expect(seen).toEqual(['a', 'c']);
    expect(frames).toHaveLength(1);
    frames.shift()!(32);
    expect(seen).toEqual(['a', 'c', 'again']);
  });

  it('draws once for every change made in one task, and nothing once gone', async () => {
    let [drawn, gone] = [0, false];
    const soon = soonOf(
      () => drawn++,
      () => gone,
    );
    soon();
    soon();
    soon();
    await Promise.resolve();
    expect(drawn).toBe(1);
    soon();
    gone = true;
    await Promise.resolve();
    expect(drawn).toBe(1);
  });
});
