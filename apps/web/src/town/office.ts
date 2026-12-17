// An office (Inside.tsx shows it): the room, which the people are drawn into, and the front wall with its door laid over them, drawn live
// on the page (officeGL.ts) from geometry a worker (office.worker.ts) lays out when what it shows changes; the worker also says where the
// people and tagged things fall as the camera passes each place, so a change never stalls a walk.
import { useEffect, useState, useSyncExternalStore } from 'react';
import type { Ground } from '#src/town/founder.tsx';
import { whereabouts } from '#src/town/whereabouts.ts';
import { groundOf, PACE } from '#src/town/ground.ts';
import type { House } from '#src/town/model.ts';
import { loadOf } from '#src/town/marks.ts';
import type { Box, Cast } from '#src/town/people.ts';
import { SQUARE } from '#src/town/room.ts';
import { lookKey, lookOf } from '@handline/app-core/look';
import { nearestTile } from '#src/town/walk.ts';
import type { Density } from '#src/town/fit.ts';
import { viewAt } from '#src/town/view.ts';
import { topsOf } from '#src/town/projected.ts';
import type { Stage } from '#src/town/crowd.ts';
import type { Screen } from '#src/town/monitors.tsx';
import type { Lean } from '#src/town/pan.ts';
import type { Shape } from '#src/town/zoom.ts';
import { roomShape } from '#src/town/officeShape.ts';
import { STOP, type Input, type Plan, type Shot } from '#src/town/officeWork.ts';
import type { Answer, Ask } from '#src/town/office.worker.ts';

/** The front wall's door box, and for each pixel column the wall's topmost row (the picture's height where the wall is not); `people`:
 *  the keys of those placed whose figure reaches into it. */
export type Front = { door: Box | null; top: Int32Array; people: string[] };
/** `plan`: what the room is drawn from (officeGL.ts); `stage`: who sits where, for the people's walks (crowd.ts); `screens`: the working
 *  agents' screens, which move. Where things fall is as seen from where the camera stood (`lean`). */
export type Drawn = {
  plan: Plan;
  w: number;
  h: number;
  cast: Cast;
  ground: Ground;
  front: Front;
  stage: Stage;
  screens: Screen[];
  /** Where the camera stood across the room, and how what is placed leans as it moves on from there (pan.ts). */
  lean: Lean;
  /** What of the picture is the room, its grounds left out: the camera keeps it filling the view (pan.ts). */
  shape: Shape;
  /** The place across from the door, where the camera stands before the founder is in, and the farthest place. */
  stops: { start: number; last: number };
};

/** The place the camera stands at for the founder at `x` across the room. */
export const stopOf = (drawn: Pick<Drawn, 'stops'>, x: number) => Math.max(0, Math.min(drawn.stops.last, Math.round(x / STOP)));

/** What a drawing shows: its decisions, each person's name, look, state, bag and whether it has mail for the founder, and whose screen stays
 *  dark, so a poll that changes nothing draws nothing. */
const sigOf = ({ house, dark, density, layout, arranged, vacant }: Input) =>
  [
    house.key,
    density,
    layout,
    arranged ? JSON.stringify(arranged.layout) : '-',
    !!vacant,
    house.turn,
    (house.teams ?? []).map((t) => `${t.id}:${t.name}`).join(','),
    ...house.people.map(
      (p) =>
        `${p.key}:${p.tag ?? p.name}:${p.teamId ?? ''}:${lookKey(lookOf(p))}:${p.activity}:${p.queue}:${p.cached}:${!!p.unread}:${loadOf(p.ctx)}:${(p.helpers ?? []).map((h) => `${h.key}:${h.name}:${!!h.unread}`).join('+')}`,
    ),
    ...(house.visitors ?? []).map((v) => `visit:${v.key}:${v.name}:${lookKey(lookOf(v))}:${v.visit?.tag}:${v.visit?.more}`),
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
  worker.onmessage = ({ data }: MessageEvent<Answer>) => ears.get(data.id)?.(data);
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

let offices = 0;

type Asked = { sig: string; stop: number | null };

/** An office laid out by the worker behind `port`, once `open`: `want` says what it shows, `go` from which place; `shown` is the latest,
 *  null until the first arrives, and stays until the next, so the office never shows blank; `laid`, the latest laid out again, which
 *  passing a place leaves as it was. `stop`: where the camera is at first. */
export function officeStore(port: Port, first: { stop?: number | null } = {}) {
  const id = ++offices;
  let plan: Plan | null = null;
  let drawn: Drawn | null = null;
  let laid: Drawn | null = null;
  let failed: string | null = null;
  let input: Input | null = null;
  let open = false;
  let asked: Asked = { sig: '', stop: first.stop ?? null };
  const heard = new Set<() => void>();
  /** Asks for `next`, with what it is laid out from when `send.input`. */
  const ask = (next: Partial<Asked>, send: { input?: boolean } = {}) => {
    asked = { ...asked, ...next };
    if (open) port.ask({ id, ...asked, input: (send.input && input) || undefined });
  };
  const hear = (answer: Answer) => {
    if ('failed' in answer) failed = answer.failed;
    else {
      plan = answer.plan ?? plan;
      if (!plan) return;
      drawn = drawnOf(plan, answer.shot);
      if (answer.plan || !laid) laid = drawn;
    }
    for (const listen of heard) listen();
  };
  return {
    shown: () => drawn,
    laid: () => laid,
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
    /** Hears the worker and asks it for what is wanted; the returned close lets the office go. */
    open: () => {
      open = true;
      const unhear = port.hear(id, hear);
      if (input) ask({}, { input: true });
      return () => {
        open = false;
        unhear();
        port.ask({ id, close: true });
      };
    },
  };
}
export type Office = ReturnType<typeof officeStore>;

/** What the page shows from the worker's `shot`: the camera's helpers made again here from the plan's numbers. */
function drawnOf(plan: Plan, shot: Shot, pitch: number | null = null): Drawn {
  const { frame, floor } = plan;
  const seen = viewAt(frame, shot.eye, pitch);
  const walk = groundOf(seen, frame, { ...PACE, tile: SQUARE, floor });
  // The way in is the free square nearest inside the door: the founder comes in on it and pushes the door open walking down from it.
  const ground = {
    ...walk,
    entry: nearestTile(floor, SQUARE, walk.entry) ?? walk.entry,
    boxOf: (tag: string) => shot.boxes.get(tag) ?? null,
  };
  return {
    plan,
    w: seen.w,
    h: seen.h,
    cast: shot.cast,
    ground,
    front: { door: shot.door, top: shot.top, people: shot.people },
    stage: plan.stage,
    screens: shot.screens,
    lean: { eye: shot.eye, w: frame.w, side: seen.side, middle: seen.middle },
    shape: roomShape(seen.toPixel, frame, pitch === null ? plan.highest : seen.toPixel(frame.w / 2, frame.wallH, 0)[1]),
    stops: { start: plan.start, last: plan.last },
  };
}

const NOBODY: Cast = { figures: [], heads: [], bubbles: [], spots: [], desks: [], papers: [], names: [], shadows: [] };

/** `drawn`'s room with the camera looking down `pitch` (view.ts viewAt), as it tilts to arrange the office: nobody in it, and the front
 *  wall's top per column worked out again for that camera. */
export function tiltedOf(drawn: Drawn, pitch: number): Drawn {
  const { plan } = drawn;
  const seen = viewAt(plan.frame, drawn.lean.eye, pitch);
  const top = topsOf({ blocks: plan.front.blocks, toPixel: seen.toPixel, w: seen.w, h: seen.h });
  const shot: Shot = { eye: drawn.lean.eye, cast: NOBODY, boxes: new Map(), door: null, top, people: [], screens: [] };
  return drawnOf(plan, shot, pitch);
}

/** The office for what `house` shows, laid out again only when that changes, not on each poll; null until its first drawing arrives.
 *  `dark`: the keys, comma-joined, whose screens stay dark till they sit; `where`: the room's key where the founder's place is kept.
 *  `drawn` is the one laid out; what is placed in the picture follows the newest itself (spots.ts). */
export function useOffice({
  house,
  dark = '',
  density = 'roomy',
  layout = 0,
  arranged,
  vacant = false,
  where = house.key,
}: {
  house: House;
  dark?: string;
  density?: Density;
  layout?: number;
  /** Undefined while it is read. */
  arranged: Input['arranged'] | undefined;
  vacant?: boolean;
  where?: string;
}): { office: Office; drawn: Drawn | null } {
  const [office] = useState(() => {
    // The founder back where it stood before, the camera across from it.
    const was = whereabouts.get().stood[where];
    return officeStore(workerPort(), { stop: was ? Math.round(was.at[0] / STOP) : null });
  });
  useEffect(() => office.open(), [office]);
  // Not till what the daemon keeps is known (undefined): an arranged office is not drawn fitted first.
  useEffect(() => {
    if (arranged !== undefined) office.want({ house, dark, density, layout, arranged, vacant });
  }, [office, house, dark, density, layout, arranged, vacant]);
  const drawn = useSyncExternalStore(office.subscribe, office.laid);
  const failed = useSyncExternalStore(office.subscribe, office.failed);
  // As when it was laid out on the page: the town's error boundary shows it.
  if (failed) throw new Error(`The office could not be drawn: ${failed}`);
  return { office, drawn };
}
