// The office's pane with the room placed where the founder's walk has it (pan.ts). The placing runs outside React renders: each step of
// the founder moves the room and tells whoever follows it (the office's canvas) in the frame the founder moved in.
import { createContext, useEffectEvent, useLayoutEffect, useRef, useState, type ReactNode, type RefObject, type UIEvent } from 'react';
import type { Founder } from '#src/town/founder.tsx';
import { useEvening } from '#src/town/daylight.ts';
import { EVENING_YARD, lawnAt } from '#src/town/palette.ts';
import { mixed, openingShare, placementOf, type Placement, type Room } from '#src/town/pan.ts';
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
  /** Come in by the `door`: the view opens on `team`, a floor point, and goes over to the founder as it walks in from the door. */
  opening?: { team: Pair; door: Pair } | null;
  /** Where the camera stands across, in metres, as it moves. */
  onEye?: (eye: number) => void;
  /** A floor point the view follows instead of the founder: the room's middle while it is arranged. */
  hold?: Pair | null;
  children: ReactNode;
}) {
  const { pane, founder, room, scale, still = false } = props;
  const [pw, ph] = props.size;
  const [placing] = useState(placingOf);
  const box = useRef<HTMLDivElement>(null);
  // How far over to the founder the opening view has gone: never back, so walking back to the door keeps the view on the founder.
  const opened = useRef(props.opening ? { ...props.opening, k: 0 } : null);
  const heard = useEffectEvent((eye: number) => props.onEye?.(eye));
  const roomNow = useEffectEvent(() => props.newest?.room() ?? room);
  const follow = props.newest?.follow;
  const focus = props.focus ?? null;
  const [fx, fy] = focus ?? [];
  const [hx, hz] = props.hold ?? [];
  // An example office stands still: React places it, so its glide starts from where it was drawn.
  const held = still && room && pw > 0 ? placementOf({ me: null, room, pane: [pw, ph], scale, still: { focus } }) : null;
  useLayoutEffect(() => {
    if (!room || pw <= 0) return;
    const place = () => {
      const me: Pair | null = hx !== undefined && hz !== undefined ? [hx, hz] : (founder.get()?.at ?? null);
      const o = opened.current;
      if (o && me) o.k = Math.max(o.k, openingShare(me, o.door));
      const k = o?.k ?? 1;
      if (o && k >= 1) opened.current = null;
      const at: Pair | null = fx === undefined || fy === undefined ? null : [fx, fy];
      const now = roomNow() ?? room;
      const on = { room: now, pane: [pw, ph] as Pair, scale };
      const p = still
        ? placementOf({ ...on, me, still: { focus: at } })
        : o && k < 1
          ? mixed({ from: placementOf({ ...on, me: o.team, held: true }), to: placementOf({ ...on, me }), k, room: now, scale })
          : placementOf({ ...on, me });
      if (!still && box.current) box.current.style.transform = transformOf(p);
      placing.put({ ...p, pane: still ? null : [pw, ph] });
      // The room is drawn from the place nearest where the camera stands.
      if (!still) heard(p.eye);
    };
    place();
    if (still) return;
    const offs = [founder.subscribe(place), ...(follow ? [follow(place)] : [])];
    return () => offs.forEach((off) => off());
  }, [placing, founder, room, follow, pw, ph, scale, still, fx, fy, hx, hz]);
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
          className="absolute top-0 left-0 origin-top-left"
          style={{
            width: room.w * scale,
            height: room.h * scale,
            // An example office glides between what it shows; a walked one follows the founder at once.
            transform: held ? transformOf(held) : undefined,
            transition: still ? 'transform 400ms, width 400ms, height 400ms' : undefined,
          }}
        >
          <RoomPlacing value={placing}>{props.children}</RoomPlacing>
        </div>
      )}
    </div>
  );
}
