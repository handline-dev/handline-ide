import { describe, expect, it } from 'vitest';
import { OFFICE_CATALOG, OFFICE_SQUARE } from '@handline/client';
import { footprintOf, labelOf, placedAt, refusalOf, squaresBetween } from '#src/town/arrange.ts';

const desk = OFFICE_CATALOG.find((k) => k.id === 'desk')!;
const SQ = OFFICE_SQUARE;

describe('arranging an office', () => {
  it('shows a footprint mirrored along x when the office is, moved by squares as shown', () => {
    const piece = { bounds: { x0: 0.1, z0: 0.2, x1: 0.5, z1: 0.6 }, shift: [1, 2] };
    const plain = footprintOf({ w: 4, flip: false }, piece, [1, 0]);
    expect(plain.x0).toBeCloseTo(0.1 + 2 * SQ);
    expect(plain.z0).toBeCloseTo(0.2 + 2 * SQ);
    const mirrored = footprintOf({ w: 4, flip: true }, piece);
    expect(mirrored.x0).toBeCloseTo(4 - (0.5 + SQ));
    expect(mirrored.x1).toBeCloseTo(4 - (0.1 + SQ));
  });

  it('shows a turned piece’s footprint turned about its pivot before it is moved', () => {
    const piece = { bounds: { x0: 0, z0: 0.3, x1: 1, z1: 0.7 }, shift: [1, 0], turn: 1, pivot: [0.5, 0.5] };
    const r = footprintOf({ w: 4, flip: false }, piece);
    expect([r.x0, r.z0, r.x1, r.z1].map((v) => Number(v.toFixed(4)))).toEqual([0.3 + SQ, 0, 0.7 + SQ, 1]);
  });

  it('places a kind with its footprint’s left back square on the square asked, mirrored or not', () => {
    for (const flip of [false, true]) {
      for (const at of [
        [0, 0],
        [3, 5],
        [7, 2],
      ] as [number, number][]) {
        const r = placedAt({ w: 6, flip }, desk, at);
        expect([r.x0, r.z0].map((v) => Math.floor(v / SQ + 1e-6))).toEqual(at);
        expect(r.x1 - r.x0).toBeCloseTo(desk.bounds.x1 - desk.bounds.x0);
      }
    }
  });

  it('counts whole squares between two floor points', () => {
    expect(squaresBetween([0, 0], [SQ * 2.4, -SQ * 0.6])).toEqual([2, -1]);
  });

  it('says a refusal without its op number or piece id, and a piece by its name', () => {
    expect(refusalOf('op 2: p12 would stand on something')).toBe('Would stand on something');
    expect(refusalOf('nothing was offered')).toBe('Nothing was offered');
    expect(labelOf('founderDesk')).toBe('Founder desk');
    expect(labelOf('desk')).toBe('Desk');
  });
});
