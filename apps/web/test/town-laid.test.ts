import { describe, expect, it } from 'vitest';
import { OFFICE_SQUARE, type Office } from '@handline/client';
import { laidOver, offOf, withOp } from '#src/town/laid.ts';
import type { OfficeLayout } from '#src/town/offer.ts';

type Piece = OfficeLayout['pieces'][number];
const box = { x0: 0, z0: 0, x1: 1, z1: 1 };
const piece = (id: string, kind: string, more: Partial<Piece> = {}): Piece => ({
  id,
  kind,
  args: {},
  shift: [0, 0],
  solid: [],
  bounds: box,
  ...more,
});
const desk = (id: string, seat: number) => piece(id, 'desk', { args: { seat } });
const layoutOf = (pieces: Piece[], { flip }: { flip: boolean } = { flip: false }): OfficeLayout => ({
  v: 1,
  w: 6,
  d: 4,
  wallH: 1,
  entry: [1, 3],
  flip,
  floor: { x0: 0, z0: 0, x1: 6, z1: 3 },
  fixed: [],
  fixed_solid: [],
  pieces,
  next: pieces.length,
});
const MIRRORED = { flip: true };
const by = { me: 'human', at: 0 };

describe('an office with the changes made here laid over it', () => {
  it('moves a piece by squares as shown, the other way along x when mirrored', () => {
    const move = { op: 'move' as const, piece: 'p1', by: [2, 1] };
    expect(withOp(layoutOf([piece('p1', 'sofa')]), move, by).pieces[0].shift).toEqual([2, 1]);
    expect(withOp(layoutOf([piece('p1', 'sofa')], MIRRORED), move, by).pieces[0].shift).toEqual([-2, 1]);
  });

  it('turns a piece a quarter clockwise as shown about its square, three as kept when mirrored, and not a kind that does not turn', () => {
    const turn = { op: 'turn' as const, piece: 'p1' };
    const turned = withOp(layoutOf([piece('p1', 'sofa')]), turn, by).pieces[0];
    expect([turned.turn, turned.pivot]).toEqual([1, [OFFICE_SQUARE * 1.5, OFFICE_SQUARE * 1.5]]);
    expect(withOp(layoutOf([piece('p1', 'sofa')], MIRRORED), turn, by).pieces[0].turn).toBe(3);
    const round = [1, 2, 3].reduce((l) => withOp(l, turn, by), layoutOf([turned])).pieces[0];
    expect(JSON.stringify(round)).toBe(JSON.stringify(piece('p1', 'sofa')));
    expect(withOp(layoutOf([piece('p1', 'cooler')]), turn, by).pieces[0].turn).toBeUndefined();
    // A desk, the owner's too, turns half round, whichever way the office is mirrored.
    expect(withOp(layoutOf([piece('p1', 'desk')]), turn, by).pieces[0].turn).toBe(2);
    expect(withOp(layoutOf([piece('p1', 'founderDesk')], MIRRORED), turn, by).pieces[0].turn).toBe(2);
  });

  it('places a kind under the next id, a desk with the next seat', () => {
    const after = withOp(layoutOf([desk('p1', 0)]), { op: 'place', kind: 'desk', at: [5, 5] }, by);
    expect(after.pieces.map((p) => [p.id, (p.args as { seat?: number }).seat])).toEqual([
      ['p1', 0],
      ['p2', 1],
    ]);
    expect(after.next).toBe(2);
  });

  it('places a desk in the seat an undone one left free', () => {
    const after = withOp(layoutOf([desk('p1', 0), desk('p3', 2)]), { op: 'place', kind: 'desk', at: [5, 5] }, by);
    expect(after.pieces.map((p) => (p.args as { seat?: number }).seat)).toEqual([0, 2, 1]);
  });

  it('removes a desk and moves the seats after it up one', () => {
    const after = withOp(layoutOf([desk('p1', 0), desk('p2', 1), desk('p3', 2)]), { op: 'remove', piece: 'p2' }, by);
    expect(after.pieces.map((p) => [p.id, (p.args as { seat?: number }).seat])).toEqual([
      ['p1', 0],
      ['p3', 1],
    ]);
  });

  it('hangs, takes down, locks and shares', () => {
    const board = layoutOf([piece('p1', 'board')]);
    const hung = withOp(board, { op: 'hang', piece: 'p1', pin: { kind: 'link', ref: 'https://a.example' } }, by);
    expect(hung.pieces[0].pins).toEqual([
      { id: 'h1', kind: 'link', ref: 'https://a.example', by: 'human', at: '1970-01-01T00:00:00.000Z' },
    ]);
    expect(withOp(hung, { op: 'unhang', piece: 'p1', pin_id: 'h1' }, by).pieces[0].pins).toEqual([]);
    const stand = layoutOf([{ ...hung.pieces[0], stand: true }]);
    expect(withOp(stand, { op: 'unhang', piece: 'p1', pin_id: 'h1' }, by).pieces).toEqual([]);
    expect(withOp(board, { op: 'lock', piece: 'p1' }, by).pieces[0].lock).toBe(true);
    expect(withOp(board, { op: 'unlock', piece: 'p1' }, by).pieces[0].lock).toBe(false);
    expect(withOp(board, { op: 'share', piece: 'p1', on: true }, by).pieces[0].shared).toBe(true);
  });

  it('numbers what comes after a hang on the floor after its stand and pin', () => {
    const after = withOp(layoutOf([piece('p1', 'sofa')]), { op: 'hang', pin: { kind: 'link', ref: 'https://a.example' } }, by);
    expect([after.pieces.length, after.next, after.next_pin]).toEqual([1, 2, 1]);
  });

  it('is at the version the last of them makes, and the office as read without any', () => {
    const office = { workspace: 'w1', version: 5, arranged: false, layout: layoutOf([piece('p1', 'sofa')]) } as Office;
    const op = { op: 'move' as const, piece: 'p1', by: [1, 0] };
    const after = laidOver(
      office,
      [6, 7].map((version) => ({ ops: [op], version, at: 0 })),
      'human',
    );
    expect([after.version, after.arranged, after.layout?.pieces[0].shift]).toEqual([7, true, [2, 0]]);
    expect(laidOver(office, [], 'human')).toBe(office);
  });
});

describe('offOf', () => {
  it('is how far each piece stands from where it was drawn, as shown, and null for one gone', () => {
    const stood = new Map([
      ['p1', [1, 1]],
      ['p2', [0, 0]],
      ['p3', [0, 0]],
    ]);
    const now = layoutOf([piece('p1', 'sofa', { shift: [3, 1] }), piece('p2', 'sofa')], MIRRORED);
    expect([...offOf(stood, now)]).toEqual([
      ['p1', [-2 * OFFICE_SQUARE, 0]],
      ['p3', null],
    ]);
  });
});
