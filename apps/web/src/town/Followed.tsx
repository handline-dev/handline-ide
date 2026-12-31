// The office's pane with the room placed where the founder's walk has it (pan.ts). The placing runs outside React renders: each step of
// the founder moves the room and tells whoever follows it (the office's canvas) in the frame the founder moved in.
import { createContext, useEffectEvent, useLayoutEffect, useRef, useState, type ReactNode, type RefObject, type UIEvent } from 'react';
import type { Founder } from '#src/town/founder.tsx';
import type { Look } from '#src/town/lookAround.ts';
import { useEvening } from '#src/town/daylight.ts';
import { EVENING_YARD, lawnAt } from '#src/town/palette.ts';
import { coversToShow, placementOf, type Placement, type Room } from '#src/town/pan.ts';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';
import type { Pair } from '#src/town/zoom.ts';

/** Where the room is placed, in a pane `pane` big; null for a room held still, which glides between places. */
export type Placed = Placement & { pane: Pair | null };

/** Where the room is placed now, and who follows it. */
export type Placing = { get: () => Placed | null; subscribe: (l: () => void) => () => void };

const numbersOf = (p: Placed) => [...p.at, p.eye, p.lean.skew, p.lean.shift, ...(p.pane ?? [])].join(',');

function placingOf() {
  const all = new Set<() => void>();
  let now: Placed | null = null;
  return {
    get: () => now,
    subscribe: (l: () => void) => {
      all.add(l);
      return () => void all.delete(l);
    },
    /** Places it at `p`, telling whoever follows it when that moved it. */
    put: (p: Placed) => {
      if (now && numbersOf(now) === numbersOf(p)) return;
      now = p;
      all.forEach((l) => l());
    },
  };
}

/** How long the view takes to move for a window. */
const GLIDE_MS = 700;

/** How much of the pane's left and right edges the camera centres beside, gliding there far slower than a window opens: a view that moved
 *  with the window made the founder queasy. `moved` is called at each step. */
function useCovered(target: Pair, moved: () => void, measured: boolean) {
  const now = useRef<Pair>(target);
  // The pane's first measure says where the camera is from the start: a room come into with a window open does not glide.
  const placed = useRef(false);
  const heard = useEffectEvent(moved);
  const [left, right] = target;
  useLayoutEffect(() => {
    if (!measured) return;
    if (!placed.current) {
      placed.current = true;
      now.current = [left, right];
      return heard();
    }
    const [l, r] = now.current;
    if (l === left && r === right) return;
    let id = 0;
    const start = performance.now();
    const step = () => {
      const t = Math.min(1, (performance.now() - start) / GLIDE_MS);
      const k = t < 0.5 ? 2 * t * t : 1 - 2 * (1 - t) * (1 - t);
      now.current = [l + (left - l) * k, r + (right - r) * k];
      heard();
      if (t < 1) id = requestFrame(step);
    };
    id = requestFrame(step);
    return () => cancelFrame(id);
  }, [left, right, measured]);
  return now;
}

/** The room's placing, for what is drawn in it. */
export const RoomPlacing = createContext<Placing | null>(null);

const transformOf = ({ at, lean }: Placement) => `translate(${at[0]}px, ${at[1]}px) matrix(1, 0, ${lean.skew}, 1, ${lean.shift}, 0)`;

/** The pane, with the room placed where the founder's walk has it. */
export function Followed(props: {
  pane: RefObject<HTMLDivElement | null>;
  founder: Founder;
  room: Room | null;
  /** The room as the newest drawing has it, placed again each time `follow` hears a new one: passing a place renders nothing. */
  newest?: { room: () => Room | null; follow: (l: () => void) => () => void };
  size: Pair;
  scale: number;
  /** The room held in the pane's middle, the camera not following: an example office, small enough to see whole. */
  still?: boolean;
  /** With `still`, the picture pixel held in the pane's middle instead. */
  focus?: Pair | null;
  /** With `still`, the canvas covers the pane only and is drawn again as the view moves, instead of covering the whole picture: a view
   *  that is dragged and zoomed would otherwise hold a canvas as big as the picture (past what a phone's web view can keep). */
  paneCanvas?: boolean;
  /** How much of the pane's left and right an open window covers: the camera centres on what is left. */
  covers?: Pair;
  /** Where the camera stands across, in metres, as it moves. */
  onEye?: (eye: number) => void;
  /** A floor point the view follows instead of the founder: the room's middle while it is arranged. */
  hold?: Pair | null;
  /** Else, the floor point a drag moved the view to (lookAround.ts). */
  look?: Look;
  children: ReactNode;
}) {
  const { pane, founder, room, scale, look, still = false, paneCanvas = false } = props;
  const [pw, ph] = props.size;
  const [placing] = useState(placingOf);
  const placeAgain = useRef<() => void>(() => {});
  const asked = still ? ([0, 0] as Pair) : (props.covers ?? ([0, 0] as Pair));
  // While arranging the camera holds a point of the room beside the panel, however much room is left.
  const covered = useCovered(props.hold ? asked : coversToShow(asked, pw), () => placeAgain.current(), pw > 0);
  const box = useRef<HTMLDivElement>(null);
  const heard = useEffectEvent((eye: number) => props.onEye?.(eye));
  const roomNow = useEffectEvent(() => props.newest?.room() ?? room);
  const follow = props.newest?.follow;
  const focus = props.focus ?? null;
  const [fx, fy] = focus ?? [];
  const [hx, hz] = props.hold ?? [];
  // An example office stands still: React places it.
  const held = still && room && pw > 0 ? placementOf({ me: null, room, pane: [pw, ph], scale, still: { focus } }) : null;
  useLayoutEffect(() => {
    if (!room || pw <= 0) return;
    const place = () => {
      const me: Pair | null = hx !== undefined && hz !== undefined ? [hx, hz] : (look?.hold() ?? founder.get()?.at ?? null);
      const at: Pair | null = fx === undefined || fy === undefined ? null : [fx, fy];
      const now = roomNow() ?? room;
      const [l, r] = covered.current;
      const on = { room: now, pane: [pw - l - r, ph] as Pair, scale };
      const placed = still ? placementOf({ ...on, me, still: { focus: at } }) : placementOf({ ...on, me });
      // Centred on what an open window leaves.
      const p = { ...placed, at: [placed.at[0] + l, placed.at[1]] as Pair };
      if (!still && box.current) box.current.style.transform = transformOf(p);
      placing.put({ ...p, pane: still && !paneCanvas ? null : [pw, ph] });
      // The room is drawn from the place nearest where the camera stands.
      if (!still) heard(p.eye);
    };
    place();
    placeAgain.current = place;
    if (still) return;
    const offs = [founder.subscribe(place), ...(follow ? [follow(place)] : []), ...(look ? [look.subscribe(place)] : [])];
    return () => offs.forEach((off) => off());
  }, [placing, founder, room, follow, look, pw, ph, scale, still, paneCanvas, covered, fx, fy, hx, hz]);
  const evening = useEvening();
  const lawn = lawnAt(evening, EVENING_YARD);
  const pinScroll = (e: UIEvent<HTMLDivElement>) => {
    e.currentTarget.scrollLeft = 0;
    e.currentTarget.scrollTop = 0;
  };
  return (
    <div
      ref={pane}
      className="relative min-h-0 min-w-0 flex-1 overflow-hidden"
      // The founder held in the middle at a wall sees past the grounds: the lawn goes on there.
      style={still ? undefined : { backgroundColor: lawn }}
      // Focus going to something out of view scrolls even a pane that hides its overflow; only the walk moves the view.
      onScroll={pinScroll}
    >
      {/* Placed only once the pane is measured, so an example office's glide starts from where it belongs. A walked one's transform is
          the placing's alone. */}
      {room && pw > 0 && (
        <div
          ref={box}
          // A layer of its own, moved at each step without painting again what lies over it, as the city's (camera.tsx Placed).
          className="absolute top-0 left-0 origin-top-left will-change-transform"
          style={{
            width: room.w * scale,
            height: room.h * scale,
            // An example office is placed by React as its view eases (tourView.ts); a walked one follows the founder at once.
            transform: held ? transformOf(held) : undefined,
          }}
        >
          <RoomPlacing value={placing}>{props.children}</RoomPlacing>
        </div>
      )}
    </div>
  );
}
