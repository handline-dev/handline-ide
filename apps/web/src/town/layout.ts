// An office's arrangement, which the dice over it rolls (Inside.tsx): which side the team rooms take, the order of the rooms beside the
// hall, the colours of rugs and sofas, and which end of the floor under the team rooms the sofa corner takes. Arrangement 0 is the office
// as first drawn; each is kept per team in this browser until rolled again.
import { usePersisted } from '#src/persist/kv.ts';
import type { Facing } from '#src/town/poses.ts';
import type { Room } from '#src/town/room.ts';

type RGB = [number, number, number];

/** Top to bottom, the rooms right of the hall (left of it when flipped). */
export type Section = 'meeting' | 'lounge' | 'kitchen';
export type Colours = { rugs: RGB[]; meeting: RGB; lounge: RGB; sofa: RGB; nook: RGB };
export type Layout = { flip: boolean; order: Section[]; colours: Colours; sofaRight: boolean };

const ORDERS: Section[][] = [
  ['meeting', 'lounge', 'kitchen'],
  ['kitchen', 'lounge', 'meeting'],
  ['lounge', 'meeting', 'kitchen'],
];
const PALETTES: Colours[] = [
  {
    rugs: [
      [150, 178, 228],
      [160, 204, 136],
      [232, 196, 140],
      [196, 168, 220],
    ],
    meeting: [242, 196, 176],
    lounge: [240, 174, 150],
    sofa: [236, 150, 120],
    nook: [120, 146, 200],
  },
  {
    rugs: [
      [168, 206, 170],
      [214, 222, 160],
      [150, 196, 200],
      [226, 206, 168],
    ],
    meeting: [220, 228, 196],
    lounge: [176, 206, 168],
    sofa: [110, 156, 120],
    nook: [216, 168, 104],
  },
  {
    rugs: [
      [164, 196, 236],
      [176, 214, 230],
      [200, 190, 232],
      [222, 214, 196],
    ],
    meeting: [208, 222, 240],
    lounge: [168, 192, 232],
    sofa: [96, 130, 196],
    nook: [226, 150, 120],
  },
  {
    rugs: [
      [236, 178, 178],
      [240, 206, 150],
      [206, 176, 210],
      [176, 206, 186],
    ],
    meeting: [244, 214, 196],
    lounge: [232, 180, 184],
    sofa: [196, 110, 124],
    nook: [120, 150, 140],
  },
];
/** How many arrangements there are: every side, order, palette and sofa corner. */
export const LAYOUTS = 2 * ORDERS.length * PALETTES.length * 2;

/** Arrangement `n` (0 till LAYOUTS), read as one digit for each choice. */
export function layoutOf(n: number): Layout {
  let k = ((Math.floor(n) % LAYOUTS) + LAYOUTS) % LAYOUTS;
  const digit = (base: number) => {
    const d = k % base;
    k = Math.floor(k / base);
    return d;
  };
  const colours = PALETTES[digit(PALETTES.length)];
  const order = ORDERS[digit(ORDERS.length)];
  const flip = digit(2) === 1;
  return { flip, order, colours, sofaRight: digit(2) === 1 };
}

/** What an arrangement looks like: in an office with no meeting room, orders that differ only by it look the same. */
const looksOf = (n: number, meeting: boolean) => {
  const l = layoutOf(n);
  return JSON.stringify({ ...l, order: l.order.filter((k) => meeting || k !== 'meeting') });
};

/** An arrangement that looks different from `n`, at random. */
export function rerolled(n: number, meeting: boolean, random = Math.random): number {
  const now = looksOf(n, meeting);
  const others = Array.from({ length: LAYOUTS }, (_, k) => k).filter((k) => looksOf(k, meeting) !== now);
  return others[Math.floor(random() * others.length)];
}

const valid = (n: unknown) => (Number.isInteger(n) && (n as number) >= 0 && (n as number) < LAYOUTS ? (n as number) : 0);

/** A facing seen in a mirror along x. */
const TURNED: Record<Facing, Facing> = { down: 'down', up: 'up', left: 'right', right: 'left' };

/** The room seen in a mirror along x, everything kept the same way up. */
export function mirrored(room: Room): Room {
  const x = (v: number) => room.w - v;
  return {
    ...room,
    // A model turned a quarter one way faces the other way in the mirror.
    blocks: room.blocks.map((b) => ({
      ...b,
      from: [x(b.to[0]), b.from[1], b.from[2]],
      to: [x(b.from[0]), b.to[1], b.to[2]],
      ...(b.turn && { turn: (4 - b.turn) % 4 }),
    })),
    places: room.places.map((p) => ({ ...p, x: x(p.x), ...(p.facing && { facing: TURNED[p.facing] }) })),
    entry: [x(room.entry[0]), room.entry[1]],
    join: room.join && [x(room.join[0]), room.join[1]],
    seats: room.seats?.map((s) => ({ ...s, x: x(s.x), ...(s.facing && { facing: TURNED[s.facing] }) })),
    made: room.made && { ...room.made, flip: !room.made.flip },
  };
}

/** A team's arrangement and the dice's roll of it; `meeting` when its office has a meeting room. A kept value that is not one reads as
 *  the first. */
export function useLayout(team: string, meeting: boolean) {
  const [n, setN] = usePersisted(`town:layout:${team}`, 0, valid);
  return [n, () => setN(rerolled(n, meeting))] as const;
}
