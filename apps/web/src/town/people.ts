// The people in the 3D room as pixel-art layers: public/town/people.png, a row per person and a column per pose, drawn at screen
// resolution over the room. At the desk, back to us or typing turned to us; idle with a live cache, a mug; with it gone, on a sofa; starting, walking in.
// Nearer room parts hide them (cover.ts). Teammates are different people while there are enough.
import type { Person } from '#src/town/model.ts';
import {
  CHAIR_MID,
  HIRE_DESK,
  MY_CHAIR,
  MY_DESK,
  onSquare,
  papersOf,
  SEAT_Z,
  SOFA_SIT,
  SQUARE,
  TABLE_UP,
  TEAM_BOARD,
  type Room,
} from '#src/town/room.ts';
import type { Seen } from '#src/town/scene3d.ts';
import { Vector3 } from 'three';
import { PERSON_PX } from '#src/town/view.ts';
import { SHEET } from '#src/town/sheet.ts';
import { rowsHere } from '#src/town/visitors.ts';
import { tagsOf } from '#src/town/projected.ts';
import { byRow, IS, type Rule } from '#src/town/cover.ts';
import type { Shadow } from '#src/town/gl.ts';

export const BUBBLE_PX = 19;
/** The walking sheet, public/town/people-walk.png: a row per person, in the order of the sitting sheet, and nine columns: down, up and
 *  left, each standing, left foot, right foot (right is left mirrored). Every cell keeps one empty row under the feet. */
export const WALK_SHEET = `${import.meta.env.BASE_URL}town/people-walk.png`;
export const WALK = { cell: [144, 240], size: [1296, 6000] } as const;
export type Facing = 'down' | 'up' | 'left' | 'right';
const WALK_COL: Record<Facing, number> = { down: 0, up: 3, left: 6, right: 6 };
const WALK_STEPS = [0, 1, 0, 2] as const;
/** The column of the walking sheet for a facing and how far the person has walked, in strides: standing, left, standing, right. */
export const walkColumn = (facing: Facing, strides: number): number => WALK_COL[facing] + WALK_STEPS[((Math.floor(strides) % 4) + 4) % 4];
const POSES = ['sit_back', 'sit_mug', 'walk_down', 'sit_type'] as const;
/** Each person's figure height per pose in sheet pixels (from the script that cut the sheet). */
const TALL: Record<Pose, number[]> = {
  sit_back: [168, 222, 186, 189, 156, 189, 168, 180, 150, 183, 174, 177, 159, 192, 165, 153, 159, 177, 171, 183, 189, 174, 159, 189, 234],
  sit_mug: [192, 207, 189, 195, 162, 186, 171, 174, 171, 177, 171, 177, 171, 192, 171, 165, 162, 174, 171, 189, 183, 168, 180, 195, 216],
  walk_down: [198, 210, 201, 183, 198, 189, 174, 183, 174, 189, 177, 186, 177, 195, 207, 171, 174, 180, 180, 177, 192, 180, 183, 198, 219],
  sit_type: [192, 207, 189, 195, 162, 186, 174, 174, 171, 177, 171, 177, 171, 192, 171, 165, 162, 174, 171, 189, 183, 168, 180, 198, 216],
};
export const SCALE = PERSON_PX / SHEET.walk; // a walking figure of median height stands PERSON_PX tall in the room
type Pose = (typeof POSES)[number];

/** How far a seated person's head stands over its chair's top, in picture pixels: low enough to leave the screen in view. */
export const OVER_CHAIR = 17;
/** The underside of a desk chair's seat, in metres. */
const CHAIR_SEAT_UNDER = 0.2;
/** How high the feet of one turned to the camera on a desk chair hang, in metres: under the seat, with the legs down. */
const CHAIR_SEAT = 0.1;
/** How far over a head its name's bottom stays, in picture pixels: clear of the marks over it (Marks.tsx). */
const NAME_OVER = 10;
/** How high a sofa sitter's feet hang, in metres: low, so it sits down in the cushion with its legs down its front. */
const SOFA_FEET = 0.02;
/** A box in picture pixels. */
export type Box = { x: number; y: number; w: number; h: number };
/** What a click opens an agent's chat from, in picture pixels: its figure, or its desk with its chair; `at` is the floor spot (metres)
 *  the founder walks to first, and `face` which way it then looks: to its right at whoever sits at the desk, by default. `right`: the
 *  desk's other side, where it stands instead when that is nearer, looking left. */
/** `where` the person is itself, for which of two beside the founder faces and which one square two share is (near.ts). `around`: the
 *  other squares about one standing. */
export type Spot = Box & {
  person: Person;
  at: [number, number];
  face?: 'up';
  right?: [number, number];
  around?: [number, number][];
  where?: [number, number];
};
/** A person's name, centred on x with its top at y. */
/** A name centred on x with its top at y, or with `up` its bottom. */
export type Name = { person: Person; x: number; y: number; up?: boolean };
/** A person drawn: its cell of the sheet (`col`, `row`) in `box`, what of the room hides it (`rule`), how far into the room it is (`z`),
 *  so the founder walks in front of or behind it, and the picture row it ends at (`cut`), if not its box's. */
export type Figure = {
  person: Person;
  col: number;
  row: number;
  box: Box;
  z: number;
  rule: Rule;
  cut?: number;
};
/** Where a mark over a person goes: the middle of its head's top, or of its chair's when nobody sits at its desk. */
export type Head = { key: string; x: number; y: number };
/** `mine`: the founder's desk, with where its name goes. */
export type Cast = {
  figures: Figure[];
  heads: Head[];
  /** Over one waiting for the founder at its desk, or, `mail`, one that wrote to the founder unread. */
  bubbles: (Box & { key: string; mail?: boolean })[];
  spots: Spot[];
  desks: Spot[];
  /** The stacks of papers on agents' desks: their queued tasks. */
  papers: Spot[];
  names: Name[];
  /** The soft dark ovals on the floor under those standing. */
  shadows: Shadow[];
  /** `seat`: its chair, where the founder sits down from `at`. */
  mine?: Box & { name: [number, number]; at: [number, number]; seat: [number, number] };
  /** The empty desk where the founder hires the next agent, with where its label goes. */
  hire?: Box & { name: [number, number]; at: [number, number] };
  /** In a team's office, its board inside the door (its page), with where the founder stands to read it. */
  board?: Box & { at: [number, number] };
  /** In the HQ, the dotted figure where the next agent hired would stand: its sheet cell in `cell`, its figure in the box. */
  join?: Box & { cell: Box; row: number; at: [number, number] };
};

/** The sheet's row whose figure the HQ's dotted outline takes: the plainest outline. */
const JOIN_ROW = 0;
/** That figure's columns in its walking-down cell, in sheet pixels, measured on the sheet. */
const JOIN_SPAN = [24, 126] as const;

/** A figure's `box` (its whole sheet cell) narrowed to the columns its figure takes, as measured on the plainest one. */
export const figureSpan = (box: Box): Box => {
  const [l, r] = JOIN_SPAN.map((c) => (c / SHEET.cell[0]) * box.w);
  return { ...box, x: box.x + l, w: r - l };
};

/** What lies flat on the floor, under a standing person's feet. */
export const FLAT = new Set(['floor', 'baseboard', 'rug', 'road', 'walk', 'grass', 'lane']);

/** The two squares just in front of one sitting on a sofa or an armchair, where the founder stops walking up to it. */
export function inFrontOf({ x, z }: { x: number; z: number }): { at: [number, number]; right: [number, number] } {
  const front = z + SOFA_SIT + SQUARE / 2;
  return { at: [onSquare(x - SQUARE / 2), front], right: [onSquare(x + SQUARE / 2), front] };
}

/** The side of a desk its papers lie on. */
function sideOf(room: Room, tag: string): 'left' | 'right' {
  const [top, paper] = [
    room.blocks.find((b) => b.tag === tag && b.part?.startsWith('desk:')),
    room.blocks.find((b) => b.tag === papersOf(tag)),
  ];
  return top && paper && paper.from[0] + paper.to[0] < top.from[0] + top.to[0] ? 'left' : 'right';
}

/** Where one standing at `place` is met: either side, and behind it and before it too. */
const besideStanding = ({ x, z }: { x: number; z: number }): Pick<Spot, 'at' | 'right' | 'around'> => ({
  at: [x - CHAIR_MID, z],
  right: [x + CHAIR_MID, z],
  around: [
    [x, z - SQUARE],
    [x, z + SQUARE],
  ],
});

/** Where every placed person is drawn, back to front, and where each is for clicks and names, and the shadows of those standing. */
export function castOf(frame: Seen, room: Room): Cast {
  const cast: Cast = { figures: [], heads: [], bubbles: [], spots: [], desks: [], papers: [], names: [], shadows: [] };
  const tags = tagsOf(room.blocks, frame);
  const boxAt = (tag: string) => tags.get(tag)?.box ?? null;
  const rows = rowsHere(room.people);
  const depthOf = (x: number, y: number, z: number) => -new Vector3(x, y, z).applyMatrix4(frame.camera.matrixWorldInverse).z;
  /** The cell box for a pose with its figure's feet (or seat) centred at (cx, bottom). */
  const boxFor = (pose: Pose, cx: number, bottom: number): Box => {
    const [w, h] = [SHEET.cell[0] * SCALE, SHEET.cell[1] * SCALE];
    return { x: cx - w / 2, y: bottom + SCALE - h, w, h }; // a cell keeps one empty row under its figure
  };

  /** The square behind a desk's chair on the left (or `right`) of the two it stands across: where the founder stands to talk, and gets
   *  into and out of the chair from. A desk faced from across, its chair on the far side, has that square beyond it. */
  const beside = (tag: string, side: 'left' | 'right' = 'left'): [number, number] => {
    const top = room.blocks.find((b) => b.tag === tag && b.part?.startsWith('desk:'));
    if (!top) return room.entry;
    const chair = room.blocks.find((b) => b.part?.startsWith('chair:') && (b.tag === tag || b.tag === tag.replace(/^desk:/, 'chair:')));
    const across = !!chair && chair.to[2] <= top.from[2];
    return [
      side === 'left' ? top.from[0] + SQUARE / 2 : top.to[0] - SQUARE / 2,
      across ? top.from[2] - 1.5 * SQUARE : top.to[2] + 1.5 * SQUARE,
    ];
  };

  /** The bubble over the head seen at `seen`: of one waiting for the founder (at its desk or come from another office, `waits`), else of one with mail for them. */
  const bubble = (p: Person, seen: Box, { waits = false } = {}) => {
    const mail = !(waits && p.activity === 'you') && !!p.unread;
    if ((waits && p.activity === 'you') || mail)
      cast.bubbles.push({ key: p.key, x: seen.x + seen.w - 8, y: seen.y - 6, w: BUBBLE_PX, h: BUBBLE_PX, mail });
  };
  for (const place of [...room.places].sort((a, b) => a.z - b.z)) {
    const p = place.person;
    const row = rows.get(place.of ?? p.key) ?? 0;
    const draw = (pose: Pose, [cx, bottom]: [number, number], rule: Rule) => {
      const box = boxFor(pose, cx, bottom);
      const tall = TALL[pose][row] * SCALE;
      const figure: Figure = { person: p, col: POSES.indexOf(pose), row, box, z: place.z, rule };
      cast.figures.push(figure);
      cast.heads.push({ key: p.key, x: cx, y: bottom - tall });
      return { x: cx - box.w / 2, y: bottom - tall, w: box.w, h: tall };
    };
    // At a table (an agent's temp on its laptop) or a desk turned to the camera: only what is nearer than the sitter, row by row, hides
    // it, never the desk and screen behind; its name goes over its head, clear of the desk, unless it sits behind a desk facing down.
    const table = place.how === 'table';
    if (table || (place.how === 'desk' && place.chair && place.turned)) {
      const [fx, fy] = frame.toPixel(place.x, CHAIR_SEAT, place.z + 0.1);
      const pose = table || p.activity === 'working' ? 'sit_type' : 'sit_mug';
      const seen = draw(pose, [fx, fy], byRow({ toPixel: frame.toPixel, depthOf, at: [place.x, place.z + 0.1], less: 0.05 }));
      const at = table
        ? { at: [place.x, place.z - TABLE_UP] as [number, number] }
        : { at: beside(`desk:${p.key}`), right: beside(`desk:${p.key}`, 'right') };
      cast.spots.push({ person: p, ...seen, ...at, where: [place.x, place.z] });
      bubble(p, seen);
      const x = seen.x + seen.w / 2;
      cast.names.push(table || place.down ? { person: p, x, y: seen.y - NAME_OVER, up: true } : { person: p, x, y: seen.y + seen.h + 1 });
      continue;
    }
    if (place.how === 'desk' && place.chair) {
      const chair = boxAt(place.chair);
      if (!chair) continue;
      // Head and shoulders show over the chair's back, the head's top 17 px above the chair's top whatever the figure's height: low
      // enough to leave the screen in view.
      const tall = TALL.sit_back[row] * SCALE;
      // Only the sitter's own chair covers it, and anything nearer than that chair: the desk and screen behind it never do.
      const tag = place.chair;
      const near = tags.get(tag)?.near ?? 1e9;
      const seen = draw('sit_back', [chair.x + chair.w / 2, chair.y - OVER_CHAIR + tall], { a: near - 0.05, b: 0, tag });
      // Seen from behind, its legs are under the desk: nothing of it shows below its seat, between the chair's legs.
      const figure = cast.figures.at(-1);
      if (figure) figure.cut = frame.toPixel(place.x, CHAIR_SEAT_UNDER, place.z + 0.08)[1];
      bubble(p, seen, { waits: true });
      cast.names.push({ person: p, x: chair.x + chair.w / 2, y: chair.y + chair.h + 1 });
      continue;
    }
    const sofa = place.how === 'sofa';
    const [fx, fy] = frame.toPixel(place.x, sofa ? SOFA_FEET : 0, place.z);
    if (!sofa) cast.shadows.push(shadowAt(frame, place.x, place.z));
    // A sitter sinks into the sofa: only what stands well in front of it hides it. One standing is hidden by what stands nearer than its
    // body, never by the floor.
    const probe = frame.toPixel(place.x, 0.5, place.z).map(Math.round) as [number, number];
    const body = depthOf(place.x, 0.45, place.z);
    const seen = sofa ? draw('sit_mug', [fx, fy], { a: -0.6, b: 0, probe }) : draw('walk_down', [fx, fy], { a: body, b: 0, skip: IS.flat });
    cast.spots.push({
      person: p,
      ...seen,
      ...(sofa ? { ...inFrontOf(place), face: 'up' } : besideStanding(place)),
      where: [place.x, place.z],
    });
    // One come from another office waits on the founder wherever it stands.
    bubble(p, seen, { waits: !!p.visit });
    cast.names.push({ person: p, x: seen.x + seen.w / 2, y: seen.y + seen.h + 1 });
  }
  for (const person of room.people) {
    const desk = boxAt(`desk:${person.key}`);
    const sat = room.places.find((pl) => pl.how === 'desk' && pl.person.key === person.key);
    const where: [number, number] | undefined = sat && [sat.x, sat.z];
    if (desk) cast.desks.push({ ...desk, person, at: beside(`desk:${person.key}`), right: beside(`desk:${person.key}`, 'right'), where });
    const papers = boxAt(papersOf(`desk:${person.key}`));
    // Just before its papers, at the desk's edge on their side (the left in a mirrored office), looking at them.
    if (papers) cast.papers.push({ ...papers, person, at: beside(`desk:${person.key}`, sideOf(room, `desk:${person.key}`)), face: 'up' });
  }
  const hire = boxAt(HIRE_DESK);
  if (hire) cast.hire = { ...hire, name: [hire.x + hire.w / 2, hire.y + hire.h + 1], at: beside(HIRE_DESK) };
  if (room.join) {
    const [x, z] = room.join;
    const [fx, fy] = frame.toPixel(x, 0, z);
    const cell = boxFor('walk_down', fx, fy);
    const tall = TALL.walk_down[JOIN_ROW] * SCALE;
    const [left, right] = JOIN_SPAN.map((c) => cell.x + c * SCALE);
    cast.join = { x: left, y: fy - tall, w: right - left, h: tall, cell, row: JOIN_ROW, at: [x - CHAIR_MID, z] };
  }
  // The team's board is read from just behind it, in the room.
  const board = boxAt(TEAM_BOARD);
  const posts = room.blocks.filter((b) => b.tag === TEAM_BOARD);
  if (board && posts.length) {
    const [x0, x1] = [Math.min(...posts.map((b) => b.from[0])), Math.max(...posts.map((b) => b.to[0]))];
    cast.board = { ...board, at: [(x0 + x1) / 2, Math.min(...posts.map((b) => b.from[2])) - SQUARE] };
  }
  // The founder's desk opens their decisions whether its papers or the desk itself is clicked.
  const seat = union(boxAt(MY_DESK), boxAt(MY_CHAIR));
  const papers = boxAt(papersOf(MY_DESK));
  const mine = union(seat, papers);
  const side = beside(MY_DESK);
  if (mine)
    cast.mine = {
      ...mine,
      name: [mine.x + mine.w / 2, mine.y + mine.h + 1],
      at: side,
      seat: [side[0] + SQUARE / 2, side[1] - 1.5 * SQUARE + SEAT_Z],
    };
  return cast;
}

/** The box round two boxes, either of them missing. */
function union(a: Box | null, b: Box | null): Box | null {
  if (!a || !b) return a ?? b;
  const [x, y] = [Math.min(a.x, b.x), Math.min(a.y, b.y)];
  return { x, y, w: Math.max(a.x + a.w, b.x + b.w) - x, h: Math.max(a.y + a.h, b.y + b.h) - y };
}

/** The shadow under a standing person at (x, z). */
function shadowAt(frame: Seen, x: number, z: number): Shadow {
  const [cx, cy] = frame.toPixel(x, 0, z);
  const [ex] = frame.toPixel(x + 0.13, 0, z);
  const [, ey] = frame.toPixel(x, 0, z + 0.07);
  return { cx, cy, rx: Math.max(1, ex - cx), ry: Math.max(1, ey - cy) };
}
