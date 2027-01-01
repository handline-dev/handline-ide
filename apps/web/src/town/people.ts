// The people in the 3D room as pixel-art layers (poses.ts), drawn at screen resolution over the room. At its desk, typing while it works
// and sitting while it waits; resting with a live cache, sitting in its chair sipping coffee now and then; with it gone, on a sofa;
// starting, at its desk as if at work. Nearer room parts hide them (cover.ts).
import type { AgentLook } from '@handline/client';
import type { Person } from '#src/town/model.ts';
import {
  ACROSS_SEAT,
  CHAIR_MID,
  HIRE_DESK,
  LIT,
  MY_CHAIR,
  MY_DESK,
  onSquare,
  papersOf,
  SEAT_Z,
  SOFA_SIT,
  SQUARE,
  TABLE_UP,
  TEAM_BOARD,
  type Block,
  type Place,
  type Room,
} from '#src/town/room.ts';
import { atWork } from '#src/town/motion.ts';
import type { Seen } from '#src/town/scene3d.ts';
import { Vector3 } from 'three';
import { PEOPLE, lookOf, looksOf } from '@handline/app-core/look';
import { tagsOf } from '#src/town/projected.ts';
import { byRow, IS, type Rule } from '#src/town/cover.ts';
import type { Shadow } from '#src/town/gl.ts';
import { DESK_D, DESK_TOP, LAP_LID, OUT_SEAT, SOFA_BACK, SOFA_SEAT, SOFA_TOP, SOFA_W } from '#src/town/furniture.ts';
import { AHEAD, DESK_EDGE, figureOf, headOver, posed, STANDING, type PoseName, type Posed } from '#src/town/poses.ts';

export const BUBBLE_PX = 19;
/** An agent's figure is drawn one picture pixel to a pixel of its sheet: the office's scale makes a picture pixel a whole number of screen
 *  pixels (Inside.tsx), so every pixel of the art is the same square. */

/** How far a seated person's head stands over its chair's top, in picture pixels: low enough to leave the screen in view. */
export const OVER_CHAIR = 25;
/** How far before its seat the feet of one turned to the camera on a desk chair rest on the floor, in metres: just past the chair's foot. */
const FEET_OUT = 0.12;
/** How high the feet of one at a table hang, in metres: under the seat, with the legs down. */
const CHAIR_SEAT = 0.1;
/** How far over a head its name's bottom stays, in picture pixels: clear of the marks over it (Marks.tsx). */
const NAME_OVER = 10;
/** How far forward of its seat a sofa sitter's feet rest on the floor, in metres: at the sofa's front, so its hips are on the cushion and
 *  its legs run down the front. */
const SOFA_FEET = 0.1;
/** The row of a seated back's cell its jumper ends at, and how far nearer than the sitter a thing must be to hide it, in metres: the back
 *  it leans on never does, the cut ending it there. */
const [HEM, PAST_BACK] = [60, 0.5];
/** Where a side sofa sitter's hips rest, the underside of its seat, from its cell's feet point in sheet pixels: behind it, and up. Its
 *  shins, ahead of that by more than a seat is deep, hang clear of the sofa's front. */
const SIDE_HIP = [-5, -12] as const;
/** How far nearer than a side sofa sitter's body a thing must be to hide it, in metres: the cushion under it never does. */
const SIDE_LESS = 0.1;
/** A box in picture pixels. */
export type Box = { x: number; y: number; w: number; h: number };
/** What a click opens an agent's chat from, in picture pixels: its figure, or its desk with its chair; `at` is the floor spot (metres)
 *  the founder stands at to be beside it (near.ts), or `right`, the desk's other side. */
/** `where` the person is itself, for which of two beside the founder faces and which one square two share is (near.ts). `around`: the
 *  other squares about one standing. */
export type Spot = Box & {
  person: Person;
  at: [number, number];
  right?: [number, number];
  around?: [number, number][];
  where?: [number, number];
};
/** A person's name, centred on x with its top at y. */
/** A name centred on x with its top at y, or with `up` its bottom. */
export type Name = { person: Person; x: number; y: number; up?: boolean };
/** A person drawn: its pose in `box`, what of the room hides it (`rule`), how far into the room it is (`z`), so the founder walks in front
 *  of or behind it, and the picture row it ends at (`cut`), if not its box's. */
export type Figure = {
  person: Person;
  /** What it is drawn as (dress.ts): a temp as its agent. */
  look: AgentLook;
  pose: Posed;
  box: Box;
  x: number;
  z: number;
  rule: Rule;
  cut?: number;
  /** The light of its screen on it, seen from behind across its desk (spritePass.ts). */
  glow?: Shadow;
};
/** Where a mark over a person goes: the middle of its head's top, or of its chair's when nobody sits at its desk. */
export type Head = { key: string; x: number; y: number };
/** `mine`: the founder's desk, with where its name goes. */
export type Cast = {
  figures: Figure[];
  heads: Head[];
  /** The mail bubble over one that wrote to the founder unread. */
  bubbles: (Box & { key: string })[];
  spots: Spot[];
  /** The other people of the board standing in it (others.ts), each a click opens the card of. */
  others: (Box & { person: Person })[];
  /** `sitter`: what shows of the one sitting at it with its back to us, which takes the click in the desk's place. */
  desks: (Spot & { sitter?: Box })[];
  /** The stacks of papers on agents' desks: their queued tasks. */
  papers: Spot[];
  names: Name[];
  /** The soft dark ovals on the floor under those standing, each with whose it is (`key`). */
  shadows: (Shadow & { key: string })[];
  /** `seat`: its chair, where the founder sits down from `at`; `down`, across the desk, facing the camera. */
  mine?: Box & { name: [number, number]; at: [number, number]; seat: [number, number]; down: boolean };
  /** The empty desk where the founder hires the next agent, with where its label goes. */
  hire?: Box & { name: [number, number] };
  /** In a team's office, its board inside the door (its page), with where the founder stands to read it. */
  board?: Box & { at: [number, number] };
  /** In the HQ, the dotted figure before the empty sofa where the next agent pinned would sit: its sheet cell in `cell`, its figure in the box. */
  join?: Box & { cell: Box };
};

/** A figure's `box` (its whole sheet cell) narrowed to the columns its look's figure takes in its pose. */
export const figureSpan = ({ box, pose, look }: Pick<Figure, 'box' | 'pose' | 'look'>): Box => {
  const { left, right } = figureOf(pose, look);
  const k = box.w / pose.sheet.cell[0];
  return { ...box, x: box.x + left * k, w: (right - left) * k };
};

/** What lies flat on the floor, under a standing person's feet. */
export const FLAT = new Set(['floor', 'baseboard', 'rug', 'road', 'walk', 'grass', 'lane']);

/** The two squares just in front of one sitting on a sofa or an armchair, the way it faces, where the founder stops walking up to it:
 *  `at` the one on the left or nearer the back wall, `right` the other. */
export function inFrontOf({ x, z, facing = 'down' }: Pick<Place, 'x' | 'z' | 'facing'>): { at: [number, number]; right: [number, number] } {
  const [fx, fz] = AHEAD[facing];
  const [ax, az] = [x + fx * SOFA_SIT + fx * (SQUARE / 2), z + fz * SOFA_SIT + fz * (SQUARE / 2)];
  if (fz) return { at: [onSquare(ax - SQUARE / 2), az], right: [onSquare(ax + SQUARE / 2), az] };
  return { at: [ax, onSquare(az - SQUARE / 2)], right: [ax, onSquare(az + SQUARE / 2)] };
}

/** The side of a desk its papers lie on. */
function sideOf(room: Room, tag: string): 'left' | 'right' {
  const [top, paper] = [
    room.blocks.find((b) => b.tag === tag && b.part?.startsWith('desk:')),
    room.blocks.find((b) => b.tag === papersOf(tag)),
  ];
  return top && paper && paper.from[0] + paper.to[0] < top.from[0] + top.to[0] ? 'left' : 'right';
}

/** The desk tagged `tag` in `room`: its top, and whether it is faced from across, its chair on the far side; null without one. */
export function deskIn(room: Pick<Room, 'blocks'>, tag: string): { top: Block; across: boolean } | null {
  const top = room.blocks.find((b) => b.tag === tag && b.part?.startsWith('desk:'));
  if (!top) return null;
  const chair = room.blocks.find((b) => b.part?.startsWith('chair:') && (b.tag === tag || b.tag === tag.replace(/^desk:/, 'chair:')));
  return { top, across: !!chair && chair.to[2] <= top.from[2] };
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

/** A pose (named `name`) to draw with its feet (or seat) at `at`, picture pixels, hidden as `rule` says, with `more` of its figure. */
type Drawing = { name: PoseName; pose: Posed; at: [number, number]; rule: Rule; more?: Partial<Figure> };

/** One facing the camera: at a table on its laptop, or at its desk, its chair turned. Typing or waiting across its desk, the desk hides
 *  what is under its far edge; on a break, it sips from a mug now and then. Its own chair, under and behind it, never hides it: the seat's
 *  front edge stands nearer than its body does. */
function facingUs(place: Place, toPixel: Seen['toPixel'], byRowAt: (z: number, less: number) => Pick<Rule, 'a' | 'b'>): Drawing {
  const z = place.z - (place.pulled ?? 0);
  const rule: Rule = { ...byRowAt(z + 0.1, 0.05), ...(place.chair && { seat: place.chair }) };
  if (place.how === 'table') return { name: 'type', pose: posed('type', 'front'), at: toPixel(place.x, CHAIR_SEAT, place.z + 0.1), rule };
  // Its chair turned out from the desk: its body over the seat, its feet on the floor before the chair.
  if (!place.down) {
    const at: [number, number] = [toPixel(place.x, OUT_SEAT, place.z)[0], toPixel(place.x, 0, place.z + FEET_OUT)[1]];
    return { name: 'chair', pose: posed('chair', 'front'), at, rule };
  }
  const act = place.person.activity;
  const name = atWork(act) ? 'type' : act === 'resting' ? 'sip' : 'sit';
  const pose = posed(name, 'front');
  const [cx, edge] = toPixel(place.x, DESK_TOP, z + ACROSS_SEAT);
  return { name, pose, at: [cx, edge - DESK_EDGE + pose.sheet.cell[1] - 1], rule };
}

/** One on a sofa, seen as it faces. Facing the camera its feet are on the floor before it, hidden by what stands nearer than they do, the sofa behind never.
 *  Sideways its hips are on its cushion, hidden by what is nearer than its body, the floor never. With its back to the camera it sits as at
 *  a desk, the sofa's back hiding all but its head and shoulders. */
function onSofa(place: Place, toPixel: Seen['toPixel'], byRowAt: (z: number, less: number) => Pick<Rule, 'a' | 'b'>): Drawing {
  const facing = place.facing ?? 'down';
  const [fx, fz] = AHEAD[facing];
  if (sideways(facing)) {
    const [hx, hy] = toPixel(place.x, SOFA_SEAT, place.z);
    const at: [number, number] = [hx - fx * SIDE_HIP[0], hy - SIDE_HIP[1]];
    const pose = { ...posed('sofa', 'side'), flip: facing === 'left' };
    return { name: 'sofa', pose, at, rule: { ...byRowAt(place.z, SIDE_LESS), skip: IS.flat } };
  }
  const at = toPixel(place.x + fx * SOFA_FEET, 0, place.z + fz * SOFA_FEET);
  if (facing === 'up') {
    // Leaning on the sofa's back: its jumper ends on the back's top edge, nothing of it drawn below.
    const [cx, cut] = toPixel(place.x, SOFA_TOP, place.z + SOFA_BACK - SOFA_SIT);
    const pose = posed('sit', 'back');
    const bottom = cut - 1 + pose.sheet.cell[1] - HEM;
    return { name: 'sit', pose, at: [cx, bottom], rule: byRowAt(place.z, PAST_BACK), more: { cut } };
  }
  // A helper's laptop stands nearer the camera than its feet, so off to one side of them in the picture: it sits behind its laptop.
  const x = place.of ? toPixel(place.x, LAP_LID.up, place.z + LAP_LID.ahead)[0] : at[0];
  return { name: 'sofa', pose: posed('sofa', 'front'), at: [x, at[1]], rule: byRowAt(place.z + SOFA_FEET, 0.05) };
}

const sideways = (facing: Place['facing']) => facing === 'left' || facing === 'right';

/** The name of one on a sofa or standing, under it; on a sideways sofa with the other of its sofa in front of it, over its head instead,
 *  clear of that one. */
function nameOf(place: Place, seen: Box, places: readonly Place[]): Name {
  const x = seen.x + seen.w / 2;
  const before = (o: Place) => {
    const same = o.how === 'sofa' && o.facing === place.facing && Math.abs(o.x - place.x) < 0.05;
    return same && o.z > place.z && o.z - place.z < SOFA_W;
  };
  if (place.how === 'sofa' && sideways(place.facing) && places.some(before))
    return { person: place.person, x, y: seen.y - NAME_OVER, up: true };
  return { person: place.person, x, y: seen.y + seen.h + 1 };
}

/** Where every placed person is drawn, back to front, and where each is for clicks and names, and the shadows of those standing. */
export function castOf(frame: Seen, room: Room): Cast {
  const cast: Cast = { figures: [], heads: [], bubbles: [], spots: [], others: [], desks: [], papers: [], names: [], shadows: [] };
  const tags = tagsOf(room.blocks, frame);
  const looks = looksOf(room.people);
  const boxAt = (tag: string) => tags.get(tag)?.box ?? null;
  const depthOf = (x: number, y: number, z: number) => -new Vector3(x, y, z).applyMatrix4(frame.camera.matrixWorldInverse).z;
  /** The cell box with its figure's feet (or seat) centred at (cx, bottom). */
  const boxFor = (pose: Posed, cx: number, bottom: number): Box => {
    const [w, h] = pose.sheet.cell;
    return { x: cx - w / 2, y: bottom + 1 - h, w, h }; // a cell keeps one empty row under its figure
  };

  /** The square behind a desk's chair on the left (or `right`) of the two it stands across: where the founder stands to talk, and gets
   *  into and out of the chair from. A desk faced from across, its chair on the far side, has that square beyond it. */
  const beside = (tag: string, side: 'left' | 'right' = 'left'): [number, number] => {
    const desk = deskIn(room, tag);
    if (!desk) return room.entry;
    const { top, across } = desk;
    return [
      side === 'left' ? top.from[0] + SQUARE / 2 : top.to[0] - SQUARE / 2,
      across ? top.from[2] - 1.5 * SQUARE : top.to[2] + 1.5 * SQUARE,
    ];
  };

  /** The mail bubble beside the head seen at `seen`, of one with mail for the founder: none while it asks them, which its Your turn
   *  hand says in the same place (Marks.tsx). */
  const bubble = (p: Person, seen: Box) => {
    if (!p.unread || p.activity === 'you') return;
    cast.bubbles.push({ key: p.key, x: seen.x + seen.w - 8, y: seen.y - 6, w: BUBBLE_PX, h: BUBBLE_PX });
  };
  const sitters = new Map<string, Box>();
  for (const place of [...room.places].sort((a, b) => a.z - b.z)) {
    const p = place.person;
    /** A pose with its feet (or seat) at `at`; what of it shows, from the top of its head, in the columns its figure takes. */
    const draw = ({ pose, at: [cx, bottom], rule, more }: Drawing): Box => {
      const look = looks.get(place.of ?? p.key) ?? lookOf(p);
      const figure: Figure = { person: p, look, pose, box: boxFor(pose, cx, bottom), x: place.x, z: place.z, rule, ...more };
      const tall = headOver(pose, look);
      cast.figures.push(figure);
      cast.heads.push({ key: p.key, x: cx, y: bottom - tall });
      const span = figureSpan(figure);
      return { x: span.x, y: bottom - tall, w: span.w, h: tall };
    };
    const byRowAt = (z: number, less: number) => byRow({ toPixel: frame.toPixel, depthOf, at: [place.x, z], less });
    // At a table (an agent's temp on its laptop) or a desk turned to the camera: only what is nearer than it, row by row, hides it, never
    // the desk and screen behind; its name goes over its head, clear of the desk, unless it sits behind a desk facing down.
    const table = place.how === 'table';
    if (table || (place.how === 'desk' && place.chair && place.turned)) {
      const drawing = facingUs(place, frame.toPixel, byRowAt);
      // Across its desk its screen faces away: its light on the face over it says it is on.
      const lit = place.down && (LIT.includes(p.activity) || !!p.pages?.length);
      const glow = lit && glowAt(frame.toPixel, place);
      const seen = draw(glow ? { ...drawing, more: { ...drawing.more, glow } } : drawing);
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
      // Head and shoulders show over the chair's back, the head's top 17 px above the chair's top: low enough to leave the screen in view.
      const name = atWork(p.activity) ? 'type' : 'sit';
      const pose = posed(name, 'back');
      const tall = headOver(pose);
      // Only the sitter's own chair covers it, and anything nearer than that chair: the desk and screen behind it never do.
      const tag = place.chair;
      const near = tags.get(tag)?.near ?? 1e9;
      const at: [number, number] = [chair.x + chair.w / 2, chair.y - OVER_CHAIR + tall];
      const seen = draw({ name, pose, at, rule: { a: near - 0.05, b: 0, tag } });
      sitters.set(p.key, seen);
      bubble(p, seen);
      cast.names.push({ person: p, x: chair.x + chair.w / 2, y: chair.y + chair.h + 1 });
      continue;
    }
    const sofa = place.how === 'sofa';
    if (!sofa) cast.shadows.push({ key: p.key, ...shadowAt(frame.toPixel, [place.x, place.z]) });
    // One standing is hidden by what stands nearer than its body, never by the floor.
    const body = depthOf(place.x, 0.45, place.z);
    const seen = sofa
      ? draw(onSofa(place, frame.toPixel, byRowAt))
      : draw({ name: 'walk', pose: STANDING, at: frame.toPixel(place.x, 0, place.z), rule: { a: body, b: 0, skip: IS.flat } });
    if (p.other) cast.others.push({ person: p, ...seen });
    else
      cast.spots.push({
        person: p,
        ...seen,
        ...(sofa ? inFrontOf(place) : besideStanding(place)),
        where: [place.x, place.z],
      });
    bubble(p, seen);
    cast.names.push(nameOf(place, seen, room.places));
  }
  for (const person of room.people) {
    const desk = boxAt(`desk:${person.key}`);
    const sat = room.places.find((pl) => pl.how === 'desk' && pl.person.key === person.key);
    const [at, right, sitter] = [beside(`desk:${person.key}`), beside(`desk:${person.key}`, 'right'), sitters.get(person.key)];
    if (desk) cast.desks.push({ ...desk, person, at, right, where: sat && [sat.x, sat.z], sitter });
    const papers = boxAt(papersOf(`desk:${person.key}`));
    // Just before its papers, at the desk's edge on their side (the left in a mirrored office).
    if (papers) cast.papers.push({ ...papers, person, at: beside(`desk:${person.key}`, sideOf(room, `desk:${person.key}`)) });
  }
  const hire = boxAt(HIRE_DESK);
  if (hire) cast.hire = { ...hire, name: [hire.x + hire.w / 2, hire.y + hire.h + 1] };
  if (room.join) {
    const [x, z] = room.join;
    const [fx, fy] = frame.toPixel(x, 0, z);
    const cell = boxFor(STANDING, fx, fy);
    // The dotted figure is the first person's (Cast.tsx).
    const { left, right } = figureOf(STANDING, PEOPLE[0]);
    const tall = headOver(STANDING, PEOPLE[0]);
    cast.join = { x: cell.x + left, y: fy - tall, w: right - left, h: tall, cell };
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
  const desk = deskIn(room, MY_DESK);
  if (mine && desk) {
    const { top, across } = desk;
    const seat: [number, number] = [top.from[0] + SQUARE, across ? top.from[2] - ACROSS_SEAT : top.to[2] + SEAT_Z];
    cast.mine = { ...mine, name: [mine.x + mine.w / 2, mine.y + mine.h + 1], at: side, seat, down: across };
  }
  return cast;
}

/** The box round two boxes, either of them missing. */
function union(a: Box | null, b: Box | null): Box | null {
  if (!a || !b) return a ?? b;
  const [x, y] = [Math.min(a.x, b.x), Math.min(a.y, b.y)];
  return { x, y, w: Math.max(a.x + a.w, b.x + b.w) - x, h: Math.max(a.y + a.h, b.y + b.h) - y };
}

/** The light of the screen of one sitting across its desk at `place`: from the screen's middle, fading up its face. */
function glowAt(toPixel: Seen['toPixel'], { x, z }: Pick<Place, 'x' | 'z'>): Shadow {
  const at = z + ACROSS_SEAT + DESK_D - 0.1;
  const [cx, cy] = toPixel(x, DESK_TOP + 0.19, at);
  const [ex] = toPixel(x + 0.3, DESK_TOP + 0.19, at);
  const [, ey] = toPixel(x, DESK_TOP + 0.65, at);
  return { cx, cy, rx: Math.max(1, ex - cx), ry: Math.max(1, cy - ey) };
}

/** The shadow under a person standing at (x, z). */
export function shadowAt(toPixel: Seen['toPixel'], [x, z]: [number, number]): Shadow {
  const [cx, cy] = toPixel(x, 0, z);
  const [ex] = toPixel(x + 0.13, 0, z);
  const [, ey] = toPixel(x, 0, z + 0.07);
  return { cx, cy, rx: Math.max(1, ex - cx), ry: Math.max(1, ey - cy) };
}
