// An office the founder arranged: its layout as kept (the pieces it was drawn with, pieces.ts, each where it was moved to) drawn again for
// the team as it is now.
// Every module with pieces, so a kept layout draws whichever order the app loaded them in.
import '#src/town/desks.ts';
import '#src/town/furnish.ts';
import '#src/town/furniture.ts';
import '#src/town/hang.ts';
import '#src/town/kit.ts';
import { mirrored } from '#src/town/layout.ts';
import type { House } from '#src/town/model.ts';
import { redraw, type Making, type Seat } from '#src/town/pieces.ts';
import { crew, pen, SQUARE, sq, type Place, type Room } from '#src/town/room.ts';
import { placeOf } from '#src/town/steady.ts';

/** An office's layout as kept: how it was drawn, the room's size and where the founder comes in, before any mirroring. */
export type Kept = Making & Pick<Room, 'w' | 'd' | 'wallH' | 'entry'>;

/** The layout an office drawn as `room` starts from, when the founder first arranges it. */
export function keptOf(room: Room): Kept | null {
  if (!room.made) return null;
  const { fixed, pieces, flip } = room.made;
  const entry: [number, number] = flip ? [room.w - room.entry[0], room.entry[1]] : room.entry;
  return { fixed, pieces, flip: flip === true, w: room.w, d: room.d, wallH: room.wallH, entry };
}

/** The seats in the order they are taken: a lounge's by their place in it, then the rest as they were drawn. */
const inOrder = (seats: Seat[]) =>
  seats
    .map((s, i) => ({ s, i }))
    .sort((a, b) => {
      const [x, y] = [a.s.order ?? Number.MAX_SAFE_INTEGER, b.s.order ?? Number.MAX_SAFE_INTEGER];
      return x - y || a.i - b.i;
    })
    .map(({ s }) => s);

/** The office `kept` draws for `house`; the screens of `dark` stay dark; `vacant`, its people do not show. `ids`, the pieces' ids in order: each piece's blocks carry its own. */
export function keptRoom({
  kept,
  house,
  dark = new Set(),
  vacant = false,
  ids,
}: {
  kept: Kept;
  house: House;
  dark?: ReadonlySet<string>;
  vacant?: boolean;
  ids?: readonly string[];
}): Room {
  const people = crew(house);
  const places: Place[] = [];
  const seats: Seat[] = [];
  const { put } = pen({ people, dark, places, decisions: house.turn, hq: house.hq === true, seats, vacant });
  const spans = redraw(put, kept, SQUARE);
  spans.forEach(([from, to], i) => {
    for (let j = from; ids && j < to; j++) put.blocks[j] = { ...put.blocks[j], piece: ids[i] };
  });
  const order = inOrder(seats);
  people.forEach((p, i) => {
    const seat = order[i];
    if (placeOf(p) === 'sofa' && seat) places.push({ person: p, x: seat.x, z: seat.z, how: 'sofa', facing: seat.facing });
  });
  // One the layout has no desk or seat for (the team grew since) stands inside the door, on a square of its own (ground.ts onSquares).
  const placed = new Set(places.map((p) => p.person));
  for (const p of people)
    if (placeOf(p) !== 'away' && !placed.has(p)) places.push({ person: p, x: kept.entry[0], z: kept.entry[1] - sq(1), how: 'door' });
  const { fixed, pieces, w, d, wallH, entry } = kept;
  const room: Room = { w, d, wallH, people, blocks: put.blocks, places, entry, made: { fixed, pieces, flip: false } };
  return kept.flip ? mirrored(room) : room;
}
