// Looking round the town by a drag on its picture: the view holds a floor point the drag moves instead of the founder, stays there once
// let go, and glides back to the founder as soon as it moves. A press that does not get past DRAG_SLOP is still a click. Fit holds the
// middle of the place the same way.
import { useEffect, useEffectEvent, useState, type RefObject } from 'react';
import { pannedTo } from '#src/town/arrangePan.ts';
import { notMine, type Founder } from '#src/town/founder.tsx';
import type { Crowd } from '#src/town/crowd.ts';
import { following, useFollowing } from '#src/town/following.ts';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';
import type { Pair } from '#src/town/zoom.ts';
import { pastSlop } from '#src/ui/dragSlop.ts';

type Ground = Parameters<typeof pannedTo>[0]['ground'];

/** The floor point the view holds while looked away from the founder (null on the founder), and who follows it. */
export type Look = {
  hold: () => Pair | null;
  subscribe: (l: () => void) => () => void;
  /** The view follows the floor point `at` gives, easing after it, till the founder moves or drags the view; null stops it. */
  follow: (at: (() => Pair | null) | null, over?: () => void) => void;
  /** The view glides to floor point `at` and holds it till the founder moves. */
  show: (at: Pair) => void;
  /** The view glides back to the founder. */
  back: () => void;
};

/** How long the view takes to come most of the way back to the founder, in seconds. */
const BACK_S = 0.07;
/** How long the view takes to come most of the way to what it follows, in seconds. */
const CHASE_S = 0.35;
/** Nearer the founder than this, in metres (under a screen pixel), the view is back on it. */
const BACK_NEAR = 0.02;

/** Where the view coming back from `hold` to the founder at `me` is `dt` seconds on; null once it is back. */
export function backStep(hold: Pair, me: Pair, dt: number): Pair | null {
  const k = 1 - Math.exp(-dt / BACK_S);
  const next: Pair = [hold[0] + (me[0] - hold[0]) * k, hold[1] + (me[1] - hold[1]) * k];
  return Math.hypot(me[0] - next[0], me[1] - next[1]) < BACK_NEAR ? null : next;
}

/** Where the view chasing `goal` from `from` is `dt` seconds on. */
export function chaseStep(from: Pair, goal: Pair, dt: number): Pair {
  const k = 1 - Math.exp(-dt / CHASE_S);
  return [from[0] + (goal[0] - from[0]) * k, from[1] + (goal[1] - from[1]) * k];
}

/** Presses on these are theirs: a sign, a button, a window over the town. */
const OWN_PRESS = 'button, a, [role="button"], [role="menu"], [data-no-walk]';

/** The view's hold, the founder at `me()`. */
function lookOf(me: () => Pair | null) {
  const all = new Set<() => void>();
  const s = {
    hold: null as Pair | null,
    from: null as Pair | null,
    frame: 0,
    last: 0,
    goal: null as (() => Pair | null) | null,
    over: null as (() => void) | null,
    left: null as Pair | null,
  };
  const put = (hold: Pair | null) => {
    if (hold === s.hold) return;
    s.hold = hold;
    all.forEach((l) => l());
  };
  const still = () => {
    cancelFrame(s.frame);
    s.frame = 0;
    s.goal = null;
    const over = s.over;
    s.over = null;
    over?.();
  };
  const chase = (now: number) => {
    const goal = s.goal?.();
    if (!goal) return void (s.frame = 0);
    const from = s.hold ?? me() ?? goal;
    const dt = Math.min(0.1, Math.max(0, (now - s.last) / 1000));
    s.last = now;
    put(chaseStep(from, goal, dt));
    s.frame = requestFrame(chase);
  };
  const tick = (now: number) => {
    s.frame = 0;
    const at = me();
    const dt = Math.max(0, (now - s.last) / 1000);
    const next = s.hold && at ? backStep(s.hold, at, Math.min(0.1, dt)) : null;
    s.last = now;
    put(next);
    if (next) s.frame = requestFrame(tick);
  };
  const back = () => {
    if (!s.hold) return;
    s.from = null;
    s.last = performance.now();
    s.frame = requestFrame(tick);
  };
  const look: Look = {
    hold: () => s.hold,
    show: (at) => {
      still();
      // Moved off from where it stands now, the founder takes the view back.
      s.from = me();
      s.last = performance.now();
      const ease = (now: number) => {
        const from = s.hold ?? me() ?? at;
        const dt = Math.max(0, (now - s.last) / 1000);
        const next = backStep(from, at, Math.min(0.1, dt));
        s.last = now;
        s.frame = next ? requestFrame(ease) : 0;
        put(next ?? at);
        // A step taken while it glided was not acted on: the view goes back for it now.
        const stands = me();
        if (!next && s.from && stands && (stands[0] !== s.from[0] || stands[1] !== s.from[1])) back();
      };
      s.frame = requestFrame(ease);
    },
    back: () => {
      still();
      back();
    },
    follow: (at, over) => {
      // Told to stop while following nobody (Fit or a drag already ended it): the view stays where that put it.
      if (!at && !s.goal) return;
      if (at) s.over = null;
      still();
      s.over = over ?? null;
      s.from = null;
      if (!at) return back();
      s.goal = at;
      s.left = me();
      s.last = performance.now();
      s.frame = requestFrame(chase);
    },
    subscribe: (l) => {
      all.add(l);
      return () => void all.delete(l);
    },
  };
  return {
    look,
    /** Moved by a drag, from where the view is now. */
    drag: (to: (from: Pair) => Pair) => {
      still();
      s.from = null;
      const from = s.hold ?? me();
      if (from) put(to(from));
    },
    /** Let go: it stays till the founder moves off where it stands now. */
    leave: () => {
      s.from = me();
    },
    /** The founder moved off where it stood when let go: the view glides back to it. */
    heard: () => {
      const at = me();
      // The founder walked off while the view followed someone: the view comes back.
      if (s.goal && s.left && at && (at[0] !== s.left[0] || at[1] !== s.left[1])) return look.follow(null);
      if (!s.hold || !s.from || s.frame || (at && at[0] === s.from[0] && at[1] === s.from[1])) return;
      s.from = null;
      s.last = performance.now();
      s.frame = requestFrame(tick);
    },
    off: () => {
      still();
      s.from = null;
      put(null);
    },
  };
}

/** While `on`, a drag over `pane` moves the view: `view()` says on what ground, at what scale and within what floor. A drag's release
 *  swallows its click, so it walks nobody and opens nothing. */
export function useLookAround({
  pane,
  founder,
  on,
  view,
}: {
  pane: RefObject<HTMLElement | null> | HTMLElement | null;
  founder: Founder;
  on: boolean;
  view: () => { ground: Ground; scale: number; size: Pair };
}): Look {
  const [l] = useState(() => lookOf(() => founder.get()?.at ?? null));
  const viewNow = useEffectEvent(view);
  useEffect(() => {
    if (!on) return;
    const off = founder.subscribe(l.heard);
    return () => {
      off();
      l.off();
    };
  }, [l, founder, on]);
  useEffect(() => {
    const el = pane && 'current' in pane ? pane.current : pane;
    if (!el || !on) return;
    let ending: (() => void) | null = null;
    const down = (e: PointerEvent) => {
      if (e.button !== 0 || notMine(e.target) || (e.target instanceof Element && e.target.closest(OWN_PRESS))) return;
      const start = { x: e.clientX, y: e.clientY };
      let last: Pair = [e.clientX, e.clientY];
      let dragging = false;
      // Nothing on the picture is text to pick: a drag selects nothing on the page.
      const noSelect = (s: Event) => s.preventDefault();
      const move = (m: PointerEvent) => {
        // A release the page never heard: the button is up.
        if (!(m.buttons & 1)) return end();
        if (!dragging && !pastSlop(start, { x: m.clientX, y: m.clientY })) return;
        dragging = true;
        const by: Pair = [m.clientX - last[0], m.clientY - last[1]];
        last = [m.clientX, m.clientY];
        const { ground, scale, size } = viewNow();
        l.drag((hold) => pannedTo({ ground, hold, by, scale, size }));
      };
      const swallow = (c: MouseEvent) => {
        c.preventDefault();
        c.stopPropagation();
      };
      const stop = () => {
        ending = null;
        window.removeEventListener('pointermove', move);
        window.removeEventListener('pointerup', end);
        window.removeEventListener('pointercancel', end);
        document.removeEventListener('selectstart', noSelect);
      };
      const end = () => {
        stop();
        if (!dragging) return;
        l.leave();
        // The click that follows the release comes in the same turn of the event loop.
        window.addEventListener('click', swallow, { capture: true, once: true });
        setTimeout(() => window.removeEventListener('click', swallow, { capture: true }), 0);
      };
      ending?.();
      // Cut off mid-drag, the view stays where it was dragged till the founder moves, as on a release.
      ending = () => {
        stop();
        if (dragging) l.leave();
      };
      window.addEventListener('pointermove', move);
      window.addEventListener('pointerup', end);
      window.addEventListener('pointercancel', end);
      document.addEventListener('selectstart', noSelect);
    };
    el.addEventListener('pointerdown', down, { capture: true });
    return () => {
      ending?.();
      el.removeEventListener('pointerdown', down, { capture: true });
    };
  }, [pane, founder, on, l]);
  return l.look;
}

/** Points `look` at the person followed, walking (`crowd`) or at their seat, till the founder moves or drags the view. */
export function useFollowView(look: Look, crowd: Crowd) {
  const followed = useFollowing();
  useEffect(() => {
    if (!followed) return look.follow(null);
    look.follow(
      () => crowd.get().get(followed)?.at ?? crowd.stage()?.seats.get(followed)?.at ?? null,
      () => following.set(null),
    );
  }, [followed, look, crowd]);
}
