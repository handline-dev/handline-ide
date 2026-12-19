import { describe, expect, it } from 'vitest';
import { byRow, FLAGS_W, flagsOf, hopAt, hopsLast, IS } from '#src/town/cover.ts';
import { CHEER_MS } from '#src/town/cheers.ts';
import type { Meta } from '#src/town/scene3d.ts';

describe('what hides a person', () => {
  it('flags each object by its kind and numbers its tag, one number for every object of a tag', () => {
    const meta: Meta[] = [
      { kind: 'none' },
      { kind: 'floor' },
      { kind: 'wall', part: 'walls' },
      { kind: 'thing', tag: 'chair:a' },
      { kind: 'door', tag: 'door:hq' },
      { kind: 'thing', tag: 'chair:a' },
    ];
    const { flags, tags } = flagsOf(meta);
    const at = (id: number) => [...flags.subarray(id * 4, id * 4 + 4)];
    expect(flags.length).toBe(FLAGS_W * 4);
    expect(at(0)).toEqual([0, 0, 0, 255]);
    expect(at(1)[0]).toBe(IS.flat);
    expect(at(2)[0]).toBe(IS.wall);
    expect(at(4)[0]).toBe(IS.door);
    expect(tags.get('chair:a')).toBe(1);
    expect(at(3)).toEqual([0, 0, 1, 255]);
    expect(at(5)).toEqual([0, 0, 1, 255]);
    expect(at(4)).toEqual([IS.door, 0, 2, 255]);
  });

  it('takes the room past a thousand objects onto more rows', () => {
    const { flags } = flagsOf(Array.from({ length: FLAGS_W + 1 }, (): Meta => ({ kind: 'wall' })));
    expect(flags.length).toBe(2 * FLAGS_W * 4);
  });

  it('puts one standing nearer row by row up its body, as the camera looking down sees it', () => {
    const toPixel = (x: number, y: number, z: number): [number, number] => [10 * x, 10 * z - 10 * y];
    const depthOf = (_x: number, y: number, z: number) => 20 - z - 0.5 * y;
    const { a, b } = byRow({ toPixel, depthOf, at: [1, 3], less: 0.05 });
    // The feet on row 30, a metre up on row 20.
    expect(a + b * 30).toBeCloseTo(17 - 0.05);
    expect(a + b * 20).toBeCloseTo(16.5 - 0.05);
  });

  it('hops twice in each third of a cheer, up 4 pixels at most, and stands still after it', () => {
    const ups = Array.from({ length: 300 }, (_, k) => hopAt((k * CHEER_MS) / 300));
    expect(Math.min(...ups)).toBeCloseTo(-4, 0);
    expect(Math.max(...ups)).toBe(0);
    expect(hopAt(0)).toBe(0);
    expect(hopAt(CHEER_MS)).toBe(0);
    expect(hopAt(-5)).toBe(0);
    // Up near the middle of the first hop, down again between hops.
    expect(hopAt(CHEER_MS * 0.05)).toBeCloseTo(-4, 0);
    expect(hopAt(CHEER_MS * 0.25)).toBe(0);
  });

  it('hops one round for a click: the same two hops, then stands still', () => {
    expect(hopsLast(1)).toBe(CHEER_MS / 3);
    expect(hopAt(hopsLast(1) * 0.15, 1)).toBeCloseTo(-4, 0);
    expect(hopAt(hopsLast(1) * 0.45, 1)).toBeCloseTo(-4, 0);
    expect(hopAt(hopsLast(1) * 1.15, 1)).toBe(0);
  });
});
