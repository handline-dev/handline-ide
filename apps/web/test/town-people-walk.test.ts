import { describe, expect, it } from 'vitest';
import { figureOf, posed, walking } from '#src/town/poses.ts';
import { FIGURES, PEOPLE } from '#src/town/figures.gen.ts';
import { frameAt } from '#src/town/spritePass.ts';

describe('the walk', () => {
  it('steps a frame every 16 cm, two steps to its four frames, then again', () => {
    expect([0, 0.16, 0.32, 0.48, 0.64, 0.7].map((m) => walking('down', m).col)).toEqual([0, 1, 2, 3, 0, 0]);
  });
  it('counts a walk backwards without a negative frame', () => {
    expect(walking('down', -0.01).col).toBe(3);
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
    const steps = { n: 4, ms: 140, phase: 0 };
    expect([0, 139, 140, 560].map((t) => frameAt(steps, t).col)).toEqual([0, 0, 1, 0]);
    expect(frameAt(steps, 100).until).toBe(140);
    expect(frameAt({ ...steps, phase: 40 }, 100)).toEqual({ col: 1, until: 240 });
  });
  it('plays a sip once in each stretch, at its own point in it, and holds the first frame between', () => {
    const sip = { ...posed('sip', 'front').frames!, phase: 0 };
    const { n, ms, idle = 0 } = sip;
    const span = (Math.round(idle / ms) + n) * ms;
    const cols = (from: number) => Array.from({ length: span / ms }, (_, i) => frameAt(sip, from + i * ms).col);
    const plays = (c: number[]) => c.flatMap((col, i) => (col === 1 ? [i] : []));
    const stretches = [0, 1, 2, 3, 4, 5].map((s) => cols(s * span));
    for (const c of stretches) {
      expect(plays(c)).toHaveLength(1);
      const at = plays(c)[0];
      expect(c.slice(at, at + n - 1)).toEqual(Array.from({ length: n - 1 }, (_, i) => i + 1));
      expect(c.filter((col) => col !== 0)).toHaveLength(n - 1);
    }
    expect(new Set(stretches.map((c) => plays(c)[0])).size).toBeGreaterThan(1);
    // Asked again while it holds, it is next due when the sip starts.
    const first = plays(stretches[0])[0];
    expect(frameAt(sip, 0).until).toBe(first * ms);
  });
  it('holds a sitter still, its frames being alike', () => {
    expect(posed('sit', 'front').frames).toBeUndefined();
  });
});

describe("a look's figure", () => {
  it("takes its own columns, mirrored with the pose, and places any look from the middle look's head", () => {
    const right = walking('right', 0);
    const left = walking('left', 0);
    const [r, l] = [figureOf(right, 3), figureOf(left, 3)];
    expect([l.left, l.right]).toEqual([48 - r.right, 48 - r.left]);
    const tops = FIGURES['walk-front'].map((f) => f[0]).sort((a, b) => a - b);
    expect(figureOf(walking('down', 0)).top).toBe(tops[tops.length >> 1]);
    expect(figureOf(walking('down', 0), PEOPLE.length)).toEqual(figureOf(walking('down', 0), 0));
  });
});
