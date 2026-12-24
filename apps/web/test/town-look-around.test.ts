import { describe, expect, it } from 'vitest';
import { backStep, chaseStep } from '#src/town/lookAround.ts';
import type { Pair } from '#src/town/zoom.ts';

describe('backStep', () => {
  it('moves the view part of the way back to the founder each frame', () => {
    const next = backStep([10, 4], [0, 0], 1 / 60);
    expect(next).not.toBeNull();
    const [x, z] = next ?? [0, 0];
    expect(x).toBeLessThan(10);
    expect(x).toBeGreaterThan(0);
    expect(z / x).toBeCloseTo(0.4);
  });

  it('is back on the founder once within two centimetres', () => {
    expect(backStep([0.015, 0], [0, 0], 1 / 60)).toBeNull();
  });

  it('gets back within 0.7 seconds from across the city', () => {
    let hold: Pair | null = [60, 30];
    let frames = 0;
    while (hold && frames < 1000) {
      hold = backStep(hold, [0, 0], 1 / 60);
      frames++;
    }
    expect(frames).toBeLessThan(42);
  });
});

describe('chaseStep', () => {
  it('moves the view part of the way to what it follows each frame', () => {
    const [x, z] = chaseStep([0, 0], [10, 4], 1 / 60);
    expect(x).toBeGreaterThan(0);
    expect(x).toBeLessThan(10);
    expect(z / x).toBeCloseTo(0.4);
  });

  it('keeps up with someone walking away', () => {
    let hold: Pair = [0, 0];
    for (let frame = 0; frame < 600; frame++) hold = chaseStep(hold, [frame / 60, 0], 1 / 60);
    expect(10 - hold[0]).toBeLessThan(1);
  });
});
