import { describe, expect, it } from 'vitest';
import type { OfficeLayout } from '#src/town/offer.ts';
import { hungAt } from '#src/town/still.ts';

const layout: OfficeLayout = {
  v: 1,
  w: 6,
  d: 4,
  wallH: 1,
  entry: [1, 3],
  flip: false,
  floor: { x0: 0, z0: 0, x1: 6, z1: 3 },
  fixed: [],
  fixed_solid: [],
  pieces: [{ id: 'p1', kind: 'board', args: {}, shift: [0, 0], solid: [], bounds: { x0: 0, z0: 0, x1: 1, z1: 1 } }],
  next: 1,
};
const link = { kind: 'link', ref: 'https://example.com/', title: 'Release' } as const;

describe('an office with a thing hung where it will hang', () => {
  it('puts a new stand on its square with the thing on it', () => {
    const at = hungAt(layout, { ...link, place: { stand: 'screen', at: [3, 4] } })!;
    const stand = at.layout.pieces.find((p) => p.id === at.piece)!;
    expect([at.piece, stand.kind, stand.pins?.map((p) => [p.kind, p.ref, p.title])]).toEqual([
      'p2',
      'screen',
      [['link', 'https://example.com/', 'Release']],
    ]);
    expect(layout.pieces).toHaveLength(1);
  });

  it('hangs it on the piece it names, and nowhere with no such place', () => {
    const at = hungAt(layout, { ...link, place: { piece: 'p1', generation: 'g' } })!;
    expect([at.piece, at.layout.pieces.length, at.layout.pieces[0].pins?.length]).toEqual(['p1', 1, 1]);
    expect(hungAt(layout, { ...link, place: { piece: 'p9' } })).toBeNull();
    expect(hungAt(layout, link)).toBeNull();
  });
});
