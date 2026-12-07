import { describe, expect, it } from 'vitest';
import { posed, walking } from '#src/town/poses.ts';
import { frameAt } from '#src/town/spritePass.ts';

describe('the walk', () => {
  it('steps a frame every 8 cm, two steps to its eight frames, then again', () => {
    expect([0, 0.08, 0.16, 0.56, 0.64, 0.7].map((m) => walking('down', m).col)).toEqual([0, 1, 2, 7, 0, 0]);
  });
  it('counts a walk backwards without a negative frame', () => {
    expect(walking('down', -0.01).col).toBe(7);
  });
  it('takes each facing from its own view, the side mirrored for left', () => {
    expect(walking('down', 0).sheet.url).toMatch(/walk-front\.png$/);
    expect(walking('up', 0).sheet.url).toMatch(/walk-back\.png$/);
    expect([walking('right', 0), walking('left', 0)].map((w) => [w.sheet.url.split('/').at(-1), w.flip])).toEqual([
      ['walk-side.png', false],
      ['walk-side.png', true],
    ]);
  });
});

describe('a pose in time', () => {
  it('shows each frame for its time, from the sprite own point in it', () => {
    const type = { ...posed('type', 'front').frames!, phase: 0 };
    expect([0, 139, 140, 560].map((t) => frameAt(type, t).col)).toEqual([0, 0, 1, 0]);
    expect(frameAt(type, 100).until).toBe(140);
    expect(frameAt({ ...type, phase: 40 }, 100)).toEqual({ col: 1, until: 240 });
  });
  it('holds a sitter still, its frames being alike', () => {
    expect(posed('sit', 'front').frames).toBeUndefined();
  });
  it('names the layer over the desk apart from the body', () => {
    expect(posed('type', 'front', { over: true }).sheet.url).toMatch(/type-front-over\.png$/);
  });
});
