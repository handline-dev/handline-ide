// A working agent's screen moves by what it does (motion.ts): text scrolls up when reading, a line types out when writing, lines run up
// a terminal when running. copyPass.ts draws the frame of the moment on that screen's own pixels, so whoever sits in front still covers
// it; here is which frame that is.
import { createContext, use, useEffectEvent, useLayoutEffect } from 'react';
import type { Box } from '#src/town/people.ts';
import type { Motion } from '#src/town/motion.ts';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';

/** What a screen shows while its agent works. */
export type Kind = 'scroll' | 'type' | 'terminal';
/** Each kind as the shader numbers it. */
export const KIND_NUMBER: Record<Kind, number> = { scroll: 0, type: 1, terminal: 2 };
/** One moving screen: its agent's `key`, its tag's number in the drawing's flags (cover.ts) and its box on the picture. */
export type Screen = { key: string; tag: number; box: Box };
/** A screen showing frame `frame` of `kind`, `bright` times its steady brightness (beatAt). */
export type ScreenAt = Screen & { kind: Kind; frame: number; bright: number };

/** How each agent moves, by key, for the screens (Inside.tsx gives the newest). */
export const MotionsOf = createContext<ReadonlyMap<string, Motion | null>>(new Map());

/** The screen of one moving so. */
export const screenKind = (motion: Motion | null | undefined): Kind =>
  motion === 'writing' ? 'type' : motion === 'running' ? 'terminal' : 'scroll';

/** Lines of text before a screen repeats, a line being a row of text over a blank row. */
export const LINES = 6;
/** Ink dimmed from the glow; a terminal's ground, of the glow; how far a page being written is from the glow toward white, so it reads
 *  apart from one being read. */
export const [DIM, DARK, PAGE] = [0.6, 0.22, 0.75];
const FRAME_MS: Record<Kind, number> = { scroll: 180, type: 150, terminal: 130 };

/** A line's length on a screen `w` wide, about 35-90% of it, the same for the same line: in whole numbers, so copyPass.ts's shader
 *  rounds it the same. */
const lengthOf = (line: number, w: number) => Math.max(3, Math.floor((w * (455 + 55 * ((line * 7919) % 13)) + 650) / 1300));

/** How many frames a screen `w` wide shows of `kind` before it starts over: a line moving up at a time, or a letter typed at a time. */
export function framesOf(kind: Kind, w: number): number {
  if (kind !== 'type') return LINES * 2;
  let n = 0;
  for (let l = 0; l < LINES; l++) n += lengthOf(l, w);
  return n;
}

/** How often a working screen's brightness steps, in ms: the room is drawn again for its light no oftener. */
export const BEAT_MS = 120;
/** How far a working screen and its light swing either way from their steady brightness, which they keep on average. */
const SWING = 0.5;
/** A slow swell and a quicker flicker over it, in ms a round. */
const [SWELL_MS, FLICKER_MS] = [2600, 700];

/** How bright a working screen and the light it gives off are at `now` (ms), 1 - SWING to 1 + SWING: it brightens and dims as its picture changes, a
 *  slow swell with a quicker flicker over it, each agent's `key` on a beat of its own, in steps of BEAT_MS. */
export function beatAt(key: string, now: number): number {
  let h = 0;
  for (const c of key) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  const phase = ((h % 1000) / 1000) * 2 * Math.PI;
  const t = Math.floor(now / BEAT_MS) * BEAT_MS;
  const swell = Math.sin((2 * Math.PI * t) / SWELL_MS + phase);
  const flicker = Math.sin((2 * Math.PI * t) / FLICKER_MS + 3 * phase);
  return 1 + SWING * (0.7 * swell + 0.3 * flicker);
}

/** Whether the viewer asks for less motion: the screens then stand still, steady. */
export const stillWanted = () => typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;

/** Which frame of `frames` a strip of `kind` shows at `now` (ms). */
export const frameAt = (kind: Kind, frames: number, now: number) => Math.floor(now / FRAME_MS[kind]) % Math.max(1, frames);

/** Each of `screens` showing the frame of the moment of what its agent does (MotionsOf) as bright as its beat has it, handed to `show`
 *  as either changes; still on its first frame, steady, when the viewer asks for less motion. `now` gives where they fall at the moment, handed over again each time `follow`
 *  hears that move. */
export function useScreens(
  show: ((at: ScreenAt[]) => void) | null,
  screens: readonly Screen[],
  { now = () => screens, follow }: { now?: () => readonly Screen[]; follow?: (l: () => void) => () => void } = {},
) {
  const motions = use(MotionsOf);
  const kinds = JSON.stringify(screens.map((s) => [s.key, screenKind(motions.get(s.key))]));
  const placed = useEffectEvent(now);
  useLayoutEffect(() => {
    if (!show) return;
    const kindOf = new Map(JSON.parse(kinds) as [string, Kind][]);
    const still = stillWanted();
    let [shown, frame] = ['', 0];
    const tick = () => {
      const t = still ? 0 : performance.now();
      const at = placed().map((s) => {
        const kind = kindOf.get(s.key) ?? 'scroll';
        return { ...s, kind, frame: frameAt(kind, framesOf(kind, s.box.w), t), bright: still ? 1 : beatAt(s.key, t) };
      });
      const key = at.map((a) => `${a.frame}:${a.bright}@${a.box.x},${a.box.y},${a.box.w}`).join(' ');
      if (key !== shown) {
        shown = key;
        show(at);
      }
    };
    const loop = () => {
      tick();
      if (!still && screens.length) frame = requestFrame(loop);
    };
    loop();
    const off = follow?.(tick);
    return () => {
      cancelFrame(frame);
      off?.();
    };
  }, [show, screens, kinds, follow]);
}
