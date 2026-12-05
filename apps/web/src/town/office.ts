// An office's drawing (Inside.tsx shows it): the room, which the people are drawn into, and the front wall with its door laid over them.
// A worker (office.worker.ts) lays it out and draws it when what it shows changes or the camera passes another place; the page only
// shows the pictures it hands back, so a change never stalls a walk.
import { useEffect, useState, useSyncExternalStore } from 'react';
import { keptAt, type Ground } from '#src/town/founder.tsx';
import { groundOf, PACE } from '#src/town/ground.ts';
import type { House } from '#src/town/model.ts';
import { loadOf } from '#src/town/marks.ts';
import type { Box, Cast } from '#src/town/people.ts';
import type { Cover, Pixels } from '#src/town/cover.ts';
import { SQUARE } from '#src/town/room.ts';
import { nearestTile } from '#src/town/walk.ts';
import type { Density } from '#src/town/fit.ts';
import { viewOf } from '#src/town/view.ts';
import type { Stage } from '#src/town/crowd.ts';
import type { Lit } from '#src/town/monitors.tsx';
import type { Lean } from '#src/town/pan.ts';
import type { Shape } from '#src/town/zoom.ts';
import { roomShape } from '#src/town/officeShape.ts';
import { OPEN } from '#src/town/swing.ts';
import { STOP, type Input, type Plan, type Shot, type Swing } from '#src/town/officeWork.ts';
import type { Answer, Ask } from '#src/town/office.worker.ts';

/** The front wall's picture, the door's box, and for each pixel column the wall's topmost row (the picture's height where the wall is
 *  not); `people` when a seated person reaches into it. `swing` asks for it drawn again with the door turned `angle` radians open, toward
 *  the viewer when `out` (null shuts it); `picture` is the latest drawn, which `subscribe` hears arrive. */
export type Front = {
  canvas: Pixels;
  door: Box | null;
  top: Int32Array;
  people: boolean;
  swing: (to: Swing) => void;
  picture: () => Pixels;
  subscribe: (listen: () => void) => () => void;
};
/** `stage`: who sits where, for the people's walks (crowd.ts); `lit`: the working agents' screens, which move. */
export type Drawn = {
  /** The room's picture, at its own size. */
  room: Pixels;
  w: number;
  h: number;
  cast: Cast;
  ground: Ground;
  front: Front;
  stage: Stage;
  lit: Lit;
  /** Where the camera stood across the room, and how the picture leans as it moves on from there (pan.ts). */
  lean: Lean;
  /** What of the room hides the people. */
  cover: Cover;
  /** What of the picture is the room, its grounds left out: the camera keeps it filling the view (pan.ts). */
  shape: Shape;
  /** The place across from the door, where the camera stands before the founder is in, and the farthest place. */
  stops: { start: number; last: number };
};

/** The place the camera stands at for the founder at `x` across the room. */
export const stopOf = (drawn: Pick<Drawn, 'stops'>, x: number) => Math.max(0, Math.min(drawn.stops.last, Math.round(x / STOP)));

/** What a drawing shows: its decisions, each person's name, state, bag and whether it has mail for the founder, and whose screen stays
 *  dark, so a poll that changes nothing draws nothing. */
const sigOf = ({ house, dark, density, layout }: Input) =>
  [
    house.key,
    density,
    layout,
    house.decisions.length,
    ...house.people.map((p) => `${p.key}:${p.name}:${p.activity}:${p.queue}:${p.cached}:${!!p.unread}:${loadOf(p.ctx)}`),
    dark,
  ].join(' ');

/** The way to the worker: asks go out, and each office hears its own answers. */
export type Port = { ask: (ask: Ask) => void; hear: (id: number, on: (answer: Answer) => void) => () => void };

let shared: Port | null = null;
/** The one worker every office on the page is drawn by, started with the first. */
function workerPort(): Port {
  if (shared) return shared;
  const worker = new Worker(new URL('./office.worker.ts', import.meta.url), { type: 'module' });
  const ears = new Map<number, (answer: Answer) => void>();
  worker.onmessage = ({ data }: MessageEvent<Answer>) => {
    const ear = ears.get(data.id);
    if (ear) return ear(data);
    // An office already gone: its pictures are not shown.
    if ('shot' in data) [data.shot.room, data.shot.wall, data.shot.id, data.shot.depth, data.shot.atlas].forEach((p) => p.close());
    if ('wall' in data) data.wall.close();
  };
  worker.onerror = (e) => console.error('office worker', e.message);
  shared = {
    ask: (ask) => worker.postMessage(ask),
    hear: (id, on) => {
      ears.set(id, on);
      return () => void ears.delete(id);
    },
  };
  return shared;
}

/** How long a picture no longer shown is kept before it is let go, for whatever still holds it to move on to the new one. */
const LET_GO_MS = 1000;
let offices = 0;

type Asked = { sig: string; stop: number | null; swing: Swing };

/** An office drawn by the worker behind `port`, once `open`: `want` says what it shows, `go` from which place; `shown` is the latest
 *  drawing, null until the first arrives, and stays until the next, so the office never shows blank. `first`: how the door stands and
 *  where the camera is at first, so the first drawing shows them so. */
export function officeStore(port: Port, first: { swing?: Swing; stop?: number | null } = {}) {
  const id = ++offices;
  let plan: Plan | null = null;
  let drawn: Drawn | null = null;
  let wall: Pixels | null = null;
  let failed: string | null = null;
  let input: Input | null = null;
  let open = false;
  let asked: Asked = { sig: '', stop: first.stop ?? null, swing: first.swing ?? null };
  const heard = new Set<() => void>();
  const walls = new Set<() => void>();
  const letGo = (pictures: (Pixels | null | undefined)[]) =>
    setTimeout(() => pictures.forEach((p) => p && 'close' in p && p.close()), LET_GO_MS);
  const shownPictures = () => [drawn?.room, drawn?.cover.id, drawn?.cover.depth, drawn?.lit.atlas, drawn?.front.canvas, wall];
  /** Asks for `next`, with what it is drawn from when `send.input`. */
  const ask = (next: Partial<Asked>, send: { input?: boolean } = {}) => {
    asked = { ...asked, ...next };
    if (open) port.ask({ id, ...asked, input: (send.input && input) || undefined });
  };
  const front = {
    swing: (to: Swing) => {
      if (JSON.stringify(to) !== JSON.stringify(asked.swing)) ask({ swing: to });
    },
    picture: () => wall!,
    subscribe: (listen: () => void) => {
      walls.add(listen);
      return () => void walls.delete(listen);
    },
  };
  const hear = (answer: Answer) => {
    if ('failed' in answer) failed = answer.failed;
    else if ('wall' in answer) {
      letGo([wall]);
      wall = answer.wall;
    } else {
      plan = answer.plan ?? plan;
      if (!plan) return;
      letGo(shownPictures());
      drawn = drawnOf(plan, answer.shot, front);
      wall = drawn.front.canvas;
    }
    if (!('wall' in answer)) for (const listen of heard) listen();
    for (const listen of walls) listen();
  };
  return {
    shown: () => drawn,
    /** Why the worker could not lay it out, when it could not. */
    failed: () => failed,
    want: (next: Input) => {
      const sig = sigOf(next);
      input = next;
      if (sig !== asked.sig) ask({ sig }, { input: true });
    },
    go: (stop: number) => {
      if (stop !== asked.stop) ask({ stop });
    },
    subscribe: (listen: () => void) => {
      heard.add(listen);
      return () => void heard.delete(listen);
    },
    /** Hears the worker and asks it for what is wanted; the returned close lets the office and its pictures go. */
    open: () => {
      open = true;
      const unhear = port.hear(id, hear);
      if (input) ask({}, { input: true });
      return () => {
        open = false;
        unhear();
        port.ask({ id, close: true });
        letGo(shownPictures());
      };
    },
  };
}
export type Office = ReturnType<typeof officeStore>;

/** The drawing the page shows from the worker's `shot`: the camera's helpers made again here from the plan's numbers. */
function drawnOf(plan: Plan, shot: Shot, wall: Pick<Front, 'swing' | 'picture' | 'subscribe'>): Drawn {
  const { frame, floor } = plan;
  const seen = viewOf({ ...frame, eye: shot.eye });
  const walk = groundOf(seen, frame, { ...PACE, tile: SQUARE, floor });
  const cover = { id: shot.id, depth: shot.depth, flags: plan.flags, tags: plan.tags };
  // The way in is the free square nearest inside the door: the founder comes in on it and pushes the door open walking down from it.
  const ground = {
    ...walk,
    entry: nearestTile(floor, SQUARE, walk.entry) ?? walk.entry,
    boxOf: (tag: string) => shot.boxes.get(tag) ?? null,
  };
  return {
    room: shot.room,
    w: seen.w,
    h: seen.h,
    cast: shot.cast,
    ground,
    front: { ...wall, canvas: shot.wall, door: shot.door, top: shot.top, people: shot.people },
    stage: plan.stage,
    lit: { screens: shot.screens, atlas: shot.atlas, ids: shot.id, flags: plan.flags },
    lean: { eye: shot.eye, w: frame.w, side: seen.side, middle: seen.middle },
    cover,
    shape: roomShape(seen.toPixel, frame, plan.highest),
    stops: { start: plan.start, last: plan.last },
  };
}

/** The office for what `house` shows, laid out again only when that changes, not on each poll; null until its first drawing arrives.
 *  `dark`: the keys, comma-joined, whose screens stay dark till they sit. */
export function useOffice({
  house,
  dark = '',
  density = 'roomy',
  layout = 0,
  cameIn = false,
}: {
  house: House;
  dark?: string;
  density?: Density;
  layout?: number;
  /** The founder walked in by the door, which stands open at first. */
  cameIn?: boolean;
}): { office: Office; drawn: Drawn | null } {
  const [office] = useState(() => {
    // The founder back where it stood before, the camera across from it; come in by the door, the door stands open.
    const at = keptAt(house.key);
    return officeStore(workerPort(), { swing: cameIn ? { angle: OPEN, out: false } : null, stop: at && Math.round(at[0] / STOP) });
  });
  useEffect(() => office.open(), [office]);
  useEffect(() => office.want({ house, dark, density, layout }), [office, house, dark, density, layout]);
  const drawn = useSyncExternalStore(office.subscribe, office.shown);
  const failed = useSyncExternalStore(office.subscribe, office.failed);
  // As when it was laid out on the page: the town's error boundary shows it.
  if (failed) throw new Error(`The office could not be drawn: ${failed}`);
  return { office, drawn };
}
