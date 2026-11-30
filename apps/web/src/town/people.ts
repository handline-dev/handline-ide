// The people in the 3D room, as stacked pixel-art layers: public/town/people.png holds a row per person and a column per pose, each
// figure bottom-centred in its cell, composed from a body and a head layer on one dot grid (3 sheet pixels a dot). They are drawn over the room's
// pixels at the screen's own resolution, never snapped to the room's grid. One at its desk sits with its back to us; an idle one with its
// prompt cache still live turns its chair to us with a mug, and once the cache runs out sits on a sofa; one starting walks in at the door on a small shadow. Whatever of the room stands nearer than a person (its chair,
// a sofa's arm) is laid back over it. Each person is one of the sheet's people, teammates different ones while there are enough.
import type { Person } from '#src/town/model.ts';
import { CHAIR_MID, HIRE_DESK, MY_CHAIR, MY_DESK, papersOf, SEAT_Z, SQUARE, type Room } from '#src/town/room.ts';
import type { Seen } from '#src/town/scene3d.ts';
import type { Picture } from '#src/town/shade.ts';
import { Vector3 } from 'three';
import { PERSON_PX } from '#src/town/view.ts';
import { figuresOf, SHEET } from '#src/town/sheet.ts';

export const BUBBLE = `${import.meta.env.BASE_URL}town/bubble.png`;
export const BUBBLE_PX = 19;
/** The walking sheet, public/town/people-walk.png: a row per person, in the order of the sitting sheet, and nine columns: down, up and
 *  left, each standing, left foot, right foot (right is left mirrored). Every cell keeps one empty row under the feet. */
export const WALK_SHEET = `${import.meta.env.BASE_URL}town/people-walk.png`;
export const WALK = { cell: [144, 240], size: [1296, 3120] } as const;
export type Facing = 'down' | 'up' | 'left' | 'right';
const WALK_COL: Record<Facing, number> = { down: 0, up: 3, left: 6, right: 6 };
const WALK_STEPS = [0, 1, 0, 2] as const;
/** The column of the walking sheet for a facing and how far the person has walked, in strides: standing, left, standing, right. */
export const walkColumn = (facing: Facing, strides: number): number => WALK_COL[facing] + WALK_STEPS[((Math.floor(strides) % 4) + 4) % 4];
const POSES = ['sit_back', 'sit_mug', 'walk_down'] as const;
/** Each person's figure height per pose in sheet pixels (from the script that cut the sheet). */
const TALL: Record<Pose, number[]> = {
  sit_back: [168, 189, 156, 222, 186, 162, 156, 195, 183, 168, 162, 234, 174],
  sit_mug: [192, 195, 162, 207, 189, 183, 177, 204, 189, 177, 168, 216, 180],
  walk_down: [198, 183, 198, 210, 201, 189, 183, 192, 177, 213, 204, 219, 192],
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
export type Spot = Box & { person: Person; at: [number, number]; face?: 'up'; right?: [number, number] };
/** A person's name, centred on x with its top at y. */
/** A name centred on x with its top at y, or with `up` its bottom. */
export type Name = { person: Person; x: number; y: number; up?: boolean };
/** A person drawn: its cell of the sheet (`col`, `row`) in `box`, the room's nearer pixels to lay over it as an image in `front`, how
 *  far into the room it is (`z`), so the founder walks in front of or behind it, and the picture row it ends at (`cut`), if not its box's. */
export type Figure = {
  person: Person;
  col: number;
  row: number;
  box: Box;
  z: number;
  front?: { url: string } & Box;
  cut?: number;
};
/** Where a mark over a person goes: the middle of its head's top, or of its chair's when nobody sits at its desk. */
export type Head = { key: string; x: number; y: number };
/** `mine`: the founder's desk, with where its name goes. */
export type Cast = {
  figures: Figure[];
  heads: Head[];
  bubbles: (Box & { key: string })[];
  spots: Spot[];
  desks: Spot[];
  /** The stacks of papers on agents' desks: their queued tasks. */
  papers: Spot[];
  names: Name[];
  /** `seat`: its chair, where the founder sits down from `at`. */
  mine?: Box & { name: [number, number]; at: [number, number]; seat: [number, number] };
  /** The empty desk where the founder hires the next agent, with where its label goes. */
  hire?: Box & { name: [number, number]; at: [number, number] };
  /** In the HQ, the dotted figure where the next agent hired would stand: its sheet cell in `cell`, its figure in the box. */
  join?: Box & { cell: Box; row: number; at: [number, number] };
};

/** The sheet's row whose figure the HQ's dotted outline takes: the plainest outline. */
const JOIN_ROW = 0;
/** That figure's columns in its walking-down cell, in sheet pixels, measured on the sheet. */
const JOIN_SPAN = [24, 126] as const;

/** What lies flat on the floor, under a standing person's feet. */
export const FLAT = new Set(['floor', 'baseboard', 'rug', 'road', 'walk', 'grass', 'lane']);

/** Every tagged object's box and its nearest depth, in one pass over the picture. */
function tagsOf(pic: Picture, frame: Seen): Map<string, { box: Box; near: number }> {
  const ends = new Map<string, [number, number, number, number, number]>();
  for (let i = 0; i < pic.id.length; i++) {
    const tag = frame.meta[pic.id[i]]?.tag;
    if (!tag) continue;
    const [x, y] = [i % pic.w, Math.floor(i / pic.w)];
    const e = ends.get(tag);
    if (e)
      [e[0], e[1], e[2], e[3], e[4]] = [
        Math.min(e[0], x),
        Math.min(e[1], y),
        Math.max(e[2], x),
        Math.max(e[3], y),
        Math.min(e[4], pic.depth[i]),
      ];
    else ends.set(tag, [x, y, x, y, pic.depth[i]]);
  }
  return new Map([...ends].map(([tag, [x0, y0, x1, y1, near]]) => [tag, { box: { x: x0, y: y0, w: x1 - x0 + 1, h: y1 - y0 + 1 }, near }]));
}

export function boxOf(pic: Picture, frame: Seen, tag: string): Box | null {
  let [x0, y0, x1, y1] = [Infinity, Infinity, -1, -1];
  for (let i = 0; i < pic.id.length; i++) {
    if (frame.meta[pic.id[i]]?.tag !== tag) continue;
    const [x, y] = [i % pic.w, Math.floor(i / pic.w)];
    [x0, y0, x1, y1] = [Math.min(x0, x), Math.min(y0, y), Math.max(x1, x), Math.max(y1, y)];
  }
  return x1 < 0 ? null : { x: x0, y: y0, w: x1 - x0 + 1, h: y1 - y0 + 1 };
}

/** How far from the camera one standing upright at (x, z) is at each picture row: a row higher up is a point higher on its body, which
 *  the camera looking down sees nearer. A chair's back just behind someone is nearer than their waist but farther than their head, and
 *  covers neither. */
export function depthByRow(
  toPixel: (x: number, y: number, z: number) => [number, number],
  depthOf: (x: number, y: number, z: number) => number,
  x: number,
  z: number,
): (row: number) => number {
  const [[, feet], [, metre]] = [toPixel(x, 0, z), toPixel(x, 1, z)];
  const [low, high] = [depthOf(x, 0, z), depthOf(x, 1, z)];
  return (row) => low + ((high - low) * (feet - row)) / (feet - metre);
}

/** The room's pixels inside `box` that `covers` picks, with where they start; none when nothing is picked. */
export function frontPixels(pic: Picture, box: Box, covers: (i: number) => boolean): { img: ImageData; x: number; y: number } | undefined {
  const [x0, y0] = [Math.max(0, Math.floor(box.x)), Math.max(0, Math.floor(box.y))];
  const [x1, y1] = [Math.min(pic.w, Math.ceil(box.x + box.w)), Math.min(pic.h, Math.ceil(box.y + box.h))];
  if (x1 <= x0 || y1 <= y0) return undefined;
  const img = new ImageData(x1 - x0, y1 - y0);
  let any = false;
  for (let y = y0; y < y1; y++) {
    for (let x = x0; x < x1; x++) {
      const i = y * pic.w + x;
      if (!pic.id[i] || !covers(i)) continue;
      img.data.set(pic.rgba.subarray(i * 4, i * 4 + 4), ((y - y0) * img.width + x - x0) * 4);
      any = true;
    }
  }
  return any ? { img, x: x0, y: y0 } : undefined;
}

/** The same pixels as a small image, for a person who sits still. */
function frontOf(pic: Picture, box: Box, covers: (i: number) => boolean): Figure['front'] {
  const px = frontPixels(pic, box, covers);
  if (!px) return undefined;
  const canvas = document.createElement('canvas');
  [canvas.width, canvas.height] = [px.img.width, px.img.height];
  canvas.getContext('2d')?.putImageData(px.img, 0, 0);
  return { url: canvas.toDataURL(), x: px.x, y: px.y, w: px.img.width, h: px.img.height };
}

/** Where every placed person is drawn, back to front, and where each is for clicks and names; door shadows go into the picture. */
export function castOf(pic: Picture, frame: Seen, room: Room): Cast {
  const cast: Cast = { figures: [], heads: [], bubbles: [], spots: [], desks: [], papers: [], names: [] };
  const tags = tagsOf(pic, frame);
  const boxAt = (tag: string) => tags.get(tag)?.box ?? null;
  const rows = figuresOf(room.people);
  const depthAt = (x: number, z: number) => {
    const [px, py] = frame.toPixel(x, 0.5, z).map(Math.round);
    return pic.depth[py * pic.w + px] ?? 1e9;
  };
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

  /** The side of a desk its papers lie on. */
  const sideOf = (tag: string): 'left' | 'right' => {
    const [top, paper] = [
      room.blocks.find((b) => b.tag === tag && b.part?.startsWith('desk:')),
      room.blocks.find((b) => b.tag === papersOf(tag)),
    ];
    return top && paper && paper.from[0] + paper.to[0] < top.from[0] + top.to[0] ? 'left' : 'right';
  };

  for (const place of [...room.places].sort((a, b) => a.z - b.z)) {
    const p = place.person;
    const row = rows.get(p.key) ?? 0;
    const draw = (pose: Pose, cx: number, bottom: number, covers: (i: number) => boolean) => {
      const box = boxFor(pose, cx, bottom);
      const tall = TALL[pose][row] * SCALE;
      const figure: Figure = { person: p, col: POSES.indexOf(pose), row, box, z: place.z, front: frontOf(pic, box, covers) };
      cast.figures.push(figure);
      cast.heads.push({ key: p.key, x: cx, y: bottom - tall });
      return { x: cx - box.w / 2, y: bottom - tall, w: box.w, h: tall };
    };
    if (place.how === 'desk' && place.chair && place.turned) {
      // Turned to the camera on its chair: only what is nearer than the sitter, row by row, hides it, never the desk and screen behind.
      const [fx, fy] = frame.toPixel(place.x, CHAIR_SEAT, place.z + 0.1);
      const depth = depthByRow(frame.toPixel, depthOf, place.x, place.z + 0.1);
      const seen = draw('sit_mug', fx, fy, (i) => pic.depth[i] < depth(Math.floor(i / pic.w)) - 0.05);
      cast.spots.push({ person: p, ...seen, at: beside(`desk:${p.key}`), right: beside(`desk:${p.key}`, 'right') });
      // Behind its desk, facing us: the name over its head, clear of the desk.
      const x = seen.x + seen.w / 2;
      cast.names.push(place.down ? { person: p, x, y: seen.y - NAME_OVER, up: true } : { person: p, x, y: seen.y + seen.h + 1 });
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
      const near = tags.get(tag)?.near ?? Infinity;
      const seen = draw(
        'sit_back',
        chair.x + chair.w / 2,
        chair.y - OVER_CHAIR + tall,
        (i) => frame.meta[pic.id[i]]?.tag === tag || pic.depth[i] < near - 0.05,
      );
      // Seen from behind, its legs are under the desk: nothing of it shows below its seat, between the chair's legs.
      const figure = cast.figures.at(-1);
      if (figure) figure.cut = frame.toPixel(place.x, CHAIR_SEAT_UNDER, place.z + 0.08)[1];
      if (p.activity === 'you') cast.bubbles.push({ key: p.key, x: seen.x + seen.w - 8, y: seen.y - 6, w: BUBBLE_PX, h: BUBBLE_PX });
      cast.names.push({ person: p, x: chair.x + chair.w / 2, y: chair.y + chair.h + 1 });
      continue;
    }
    const sofa = place.how === 'sofa';
    const [fx, fy] = frame.toPixel(place.x, sofa ? SOFA_FEET : 0, place.z);
    if (!sofa) shadowAt(pic, frame, place.x, place.z);
    // A sitter sinks into the sofa: only what stands well in front of it hides it. One standing is hidden by what stands nearer than its
    // body, never by the floor.
    const depth = depthAt(place.x, place.z);
    const body = depthOf(place.x, 0.45, place.z);
    const seen = sofa
      ? draw('sit_mug', fx, fy, (i) => pic.depth[i] < depth - 0.6)
      : draw('walk_down', fx, fy, (i) => !FLAT.has(frame.meta[pic.id[i]]?.kind ?? '') && pic.depth[i] < body);
    cast.spots.push({
      person: p,
      ...seen,
      ...(sofa
        ? { at: [place.x, place.z + 0.55], face: 'up' }
        : { at: [place.x - CHAIR_MID, place.z], right: [place.x + CHAIR_MID, place.z] }),
    });
    cast.names.push({ person: p, x: seen.x + seen.w / 2, y: seen.y + seen.h + 1 });
  }
  for (const person of room.people) {
    const desk = boxAt(`desk:${person.key}`);
    if (desk) cast.desks.push({ ...desk, person, at: beside(`desk:${person.key}`), right: beside(`desk:${person.key}`, 'right') });
    const papers = boxAt(papersOf(`desk:${person.key}`));
    // Just before its papers, at the desk's edge on their side (the left in a mirrored office), looking at them.
    if (papers) cast.papers.push({ ...papers, person, at: beside(`desk:${person.key}`, sideOf(`desk:${person.key}`)), face: 'up' });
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
  // The founder's desk opens their decisions whether its papers or the desk itself is clicked.
  const mine = union(union(boxAt(MY_DESK), boxAt(MY_CHAIR)), boxAt(papersOf(MY_DESK)));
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

/** A soft dark oval on the floor under a standing person. */
function shadowAt(pic: Picture, frame: Seen, x: number, z: number) {
  const [cx, cy] = frame.toPixel(x, 0, z);
  const [ex] = frame.toPixel(x + 0.13, 0, z);
  const [, ey] = frame.toPixel(x, 0, z + 0.07);
  const [rx, ry] = [Math.max(1, ex - cx), Math.max(1, ey - cy)];
  for (let y = Math.floor(cy - ry); y <= cy + ry; y++) {
    for (let px = Math.floor(cx - rx); px <= cx + rx; px++) {
      if (((px - cx) / rx) ** 2 + ((y - cy) / ry) ** 2 > 1 || px < 0 || y < 0 || px >= pic.w || y >= pic.h) continue;
      const i = (y * pic.w + px) * 4;
      pic.rgba.set([pic.rgba[i] * 0.82, pic.rgba[i + 1] * 0.8, pic.rgba[i + 2] * 0.84, pic.rgba[i + 3]], i);
    }
  }
}
