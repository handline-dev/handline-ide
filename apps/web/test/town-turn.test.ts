import { describe, expect, it } from 'vitest';
import { OFFICE_CATALOG, OFFICE_SQUARE } from '@handline/client';
import '#src/town/kit.ts';
import '#src/town/furnish.ts';
import '#src/town/desks.ts';
import { pivotOf } from '#src/town/arrange.ts';
import { drawPiece, turnedPoint, turnedRect, type Piece, type Seat } from '#src/town/pieces.ts';
import { mirrored } from '#src/town/layout.ts';
import { pen, standsOn, type Block, type Room } from '#src/town/room.ts';

const SQ = OFFICE_SQUARE;
const kind = (id: string) => OFFICE_CATALOG.find((k) => k.id === id)!;
const around = (blocks: Block[]) =>
  blocks
    .map(standsOn)
    .reduce((a, r) => ({ x0: Math.min(a.x0, r.x0), z0: Math.min(a.z0, r.z0), x1: Math.max(a.x1, r.x1), z1: Math.max(a.z1, r.z1) }));
const fixed = (r: Record<string, number>) => Object.fromEntries(Object.entries(r).map(([k, v]) => [k, Number(v.toFixed(4))]));

/** Catalog kind `id` drawn turned `turn` times and moved by `shift`: its blocks and the seats it set. */
function drawn(id: string, turn: number, shift: [number, number] = [0, 0]) {
  const k = kind(id);
  const seats: Seat[] = [];
  const { blocks, put } = pen({ people: [], dark: new Set(), places: [], decisions: 0, seats });
  const p: Piece = { kind: k.piece, args: structuredClone(k.args) as Piece['args'], shift, turn, pivot: pivotOf(k.bounds) };
  drawPiece(put, p, SQ);
  return { blocks, seats, pivot: pivotOf(k.bounds) };
}

describe('a desk turned half round', () => {
  it('stands where the daemon puts it turned, drawn facing the other way and seating its sitter there', () => {
    const flat = around(drawn('desk', 0).blocks);
    const { blocks, pivot } = drawn('desk', 2, [1, 1]);
    const [[ax, az], [bx, bz]] = [turnedPoint([flat.x0, flat.z0], 2, pivot), turnedPoint([flat.x1, flat.z1], 2, pivot)];
    const want = { x0: Math.min(ax, bx) + SQ, z0: Math.min(az, bz) + SQ, x1: Math.max(ax, bx) + SQ, z1: Math.max(az, bz) + SQ };
    // The chair across the desk is drawn a little less deep than the one before it, so it stays inside what the daemon holds.
    const got = fixed(around(blocks));
    expect([got.x0, got.x1, got.z1]).toEqual([want.x0, want.x1, want.z1].map((v) => Number(v.toFixed(4))));
    expect(got.z0).toBeGreaterThanOrEqual(Number(want.z0.toFixed(4)));
  });
});

describe('a desk offered either way and turned half round', () => {
  it.each([
    ['desk', { x: 1, z: 2, seat: 0 }],
    ['founderDesk', { x: 1, z: 2 }],
  ])('keeps the %s floor the daemon turns, the chair included', (kindName, args) => {
    const floor = (down: boolean, turn: number, pivot?: [number, number]) => {
      const { blocks, put } = pen({ people: [], dark: new Set(), places: [], decisions: 0, seats: [] });
      const p: Piece = { kind: kindName, args: { ...args, down }, shift: [0, 0], turn, ...(pivot && { pivot }) };
      drawPiece(put, p, SQ);
      return { all: around(blocks), solid: blocks.filter((b) => b.solid).map(standsOn) };
    };
    for (const down of [false, true]) {
      const flat = floor(down, 0);
      const pivot = pivotOf(flat.all);
      const want = flat.solid.map((r) => turnedRect(r, 2, pivot));
      expect(floor(down, 2, pivot).solid.map(fixed)).toEqual(want.map(fixed));
    }
  });
});

describe('a turned piece', () => {
  it('stands on its footprint turned about its pivot, then moved', () => {
    const flat = around(drawn('sofa', 0).blocks);
    const { blocks, pivot } = drawn('sofa', 1, [2, 1]);
    const [[ax, az], [bx, bz]] = [turnedPoint([flat.x0, flat.z0], 1, pivot), turnedPoint([flat.x1, flat.z1], 1, pivot)];
    const want = { x0: Math.min(ax, bx) + 2 * SQ, z0: Math.min(az, bz) + SQ, x1: Math.max(ax, bx) + 2 * SQ, z1: Math.max(az, bz) + SQ };
    expect(fixed(around(blocks))).toEqual(fixed(want));
  });

  it('seats its sitters the way it faces, a quarter round each turn', () => {
    expect([0, 1, 2, 3, 4].map((t) => drawn('sofa', t).seats.map((s) => s.facing ?? 'down'))).toEqual([
      ['down', 'down'],
      ['left', 'left'],
      ['up', 'up'],
      ['right', 'right'],
      ['down', 'down'],
    ]);
    expect(drawn('armchair', 3).seats.map((s) => s.facing)).toEqual(['right']);
    const [flat, turned] = [drawn('armchair', 0), drawn('armchair', 1)];
    expect(turned.seats.map((s) => [s.x, s.z])).toEqual(flat.seats.map((s) => turnedPoint([s.x, s.z], 1, turned.pivot)));
  });

  it('lays a rolled edge the other way and draws its model turned on an odd turn', () => {
    const rounds = (t: number) => drawn('sofa', t).blocks.flatMap((b) => (b.round ? [b.round] : []));
    expect(rounds(1)).toEqual(rounds(0).map((r) => ({ x: 'z', z: 'x', y: 'y' })[r]));
    expect(rounds(2)).toEqual(rounds(0));
    const models = (t: number) => drawn('lowBookcase', t).blocks.filter((b) => b.model);
    expect(models(0).every((b) => b.turn === undefined)).toBe(true);
    expect(new Set(models(3).map((b) => b.turn))).toEqual(new Set([3]));
  });

  it('draws a turned model the other way round in a mirrored office', () => {
    const { blocks } = drawn('lowBookcase', 3);
    const room: Room = { w: 6, d: 4, wallH: 1, people: [], blocks, places: [], entry: [0, 0] };
    expect(new Set(mirrored(room).blocks.flatMap((b) => (b.model ? [b.turn] : [])))).toEqual(new Set([1]));
  });
});
