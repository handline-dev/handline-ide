// A working agent's screen moves by what it does (motion.ts): reading, its lines of text scroll up; writing, a line types out on a white
// page with a cursor at its end; running something, lines run up a dark terminal. Each lit screen of a drawing (by its tag, room.ts
// screenOf) gets a strip of frames per kind, one frame under the next, in one atlas; the office's picture (pixelView.ts) shows the frame of
// the moment on that screen's own pixels, by their object ids, so whoever sits in front of it still covers it.
import { createContext, use, useLayoutEffect } from 'react';
import type { PixelView } from '#src/town/pixelView.ts';
import type { Box } from '#src/town/people.ts';
import type { Motion } from '#src/town/motion.ts';
import type { Cover } from '#src/town/cover.ts';

/** What a screen shows while its agent works. */
export type Kind = 'scroll' | 'type' | 'terminal';
const KINDS: Kind[] = ['scroll', 'type', 'terminal'];
/** A strip of `frames` frames in the atlas, from its top at column x. */
export type Strip = { x: number; frames: number };
/** One moving screen: its agent's `key`, its tag's number in the drawing's flags (cover.ts), its box on the picture and its strips. */
export type Screen = { key: string; tag: number; box: Box; strips: Record<Kind, Strip> };
/** A drawing's moving screens: the strips of them all in `atlas`, and the drawing's object ids and their flags to find their pixels. */
export type Lit = { screens: Screen[]; atlas: HTMLCanvasElement; ids: HTMLCanvasElement; flags: Uint8Array };

/** How each agent moves, by key, for the screens (Inside.tsx gives the newest). */
export const MotionsOf = createContext<ReadonlyMap<string, Motion | null>>(new Map());

/** The screen of one moving so. */
export const screenKind = (motion: Motion | null | undefined): Kind =>
  motion === 'writing' ? 'type' : motion === 'running' ? 'terminal' : 'scroll';

/** Lines of text before a strip repeats, a line being a row of text over a blank row. */
const LINES = 6;
const DIM = 0.6;
/** A terminal's ground, of the screen's glow. */
const DARK = 0.22;
/** How far a page being written is from the glow toward white, so it reads apart from one being read. */
const PAGE = 0.75;
const FRAME_MS: Record<Kind, number> = { scroll: 180, type: 150, terminal: 130 };

/** A line's length, the same for the same line. */
const lengthOf = (line: number, w: number) => Math.max(3, Math.round(w * (0.35 + 0.55 * (((line * 7919) % 13) / 13))));
/** Whether a line has ink at x: its word breaks. */
const ink = (line: number, x: number, w: number) => x >= 1 && x < lengthOf(line, w) && (x + line * 3) % 6 !== 5;

/** For a frame of a kind, whether (x, y) of a screen w by h is ink, and whether it is the cursor. */
export function painter(
  kind: Kind,
  w: number,
  h: number,
): { frames: number; at: (f: number, x: number, y: number) => 'ink' | 'cursor' | null } {
  if (kind !== 'type') {
    const frames = LINES * 2;
    return { frames, at: (f, x, y) => ((y + f) % 2 === 0 && ink(Math.floor((y + f) / 2) % LINES, x, w) ? 'ink' : null) };
  }
  // One letter a frame along each line, the cursor after the last; once the screen is full its lines move up one.
  const rows = Math.max(1, Math.floor((h + 1) / 2));
  const starts: number[] = [];
  let n = 0;
  for (let l = 0; l < LINES; l++) {
    starts.push(n);
    n += lengthOf(l, w);
  }
  return {
    frames: n,
    at: (f, x, y) => {
      const line = starts.filter((s) => s <= f).length - 1;
      const top = Math.max(0, line - rows + 1);
      if (y % 2 !== 0) return null;
      const l = top + y / 2;
      if (l > line) return null;
      const typed = l < line ? lengthOf(l, w) : f - starts[l] + 1;
      if (l === line && x === typed) return 'cursor';
      return x < typed && ink(l, x, w) ? 'ink' : null;
    },
  };
}

/** Where each screen's strips go in the atlas, from the screens' sizes: per screen, the three kinds side by side, each its box wide and
 *  its frames under each other; the atlas is as wide as them all and as tall as the longest. */
export function atlasOf(boxes: readonly Box[]): { strips: Record<Kind, Strip>[]; w: number; h: number } {
  let [x, h] = [0, 1];
  const strips = boxes.map((box) => {
    const each = {} as Record<Kind, Strip>;
    for (const kind of KINDS) {
      const { frames } = painter(kind, box.w, box.h);
      each[kind] = { x, frames };
      [x, h] = [x + box.w, Math.max(h, frames * box.h)];
    }
    return each;
  });
  return { strips, w: Math.max(1, x), h };
}

/** The moving screens of a drawing: each tag in `tags` (projected.ts tagsOf) starting `screen:` that the drawing's `cover` holds, lit
 *  `glow`. */
export function litOf(tags: ReadonlyMap<string, { box: Box }>, cover: Cover, glow: readonly number[]): Lit {
  const found = [...tags].filter(([tag, { box }]) => tag.startsWith('screen:') && cover.tags.has(tag) && box.w > 0 && box.h > 0);
  const { strips, w, h } = atlasOf(found.map(([, { box }]) => box));
  const atlas = Object.assign(document.createElement('canvas'), { width: w, height: h });
  const img = new ImageData(w, h);
  const screens = found.map(([tag, { box }], k) => {
    for (const kind of KINDS) paint({ img, x0: strips[k][kind].x, kind, box, glow });
    return { key: tag.slice('screen:'.length), tag: cover.tags.get(tag)!, box, strips: strips[k] };
  });
  atlas.getContext('2d')?.putImageData(img, 0, 0);
  return { screens, atlas, ids: cover.id, flags: cover.flags };
}

/** A kind's frames, one under the next, at column `x0` of `img`: ink is the glow dimmed; a page being written is white where it is blank. */
function paint({ img, x0, kind, box: { w, h }, glow }: { img: ImageData; x0: number; kind: Kind; box: Box; glow: readonly number[] }) {
  const { frames, at } = painter(kind, w, h);
  const [ground, text] = kind === 'terminal' ? [DARK, 1] : [1, DIM];
  for (let f = 0; f < frames; f++)
    for (let y = 0; y < h; y++)
      for (let x = 0; x < w; x++) {
        const p = at(f, x, y);
        const shade = p === 'cursor' ? DIM * DIM : p ? text : ground;
        const page = kind === 'type' && !p ? PAGE : 0;
        const i = ((f * h + y) * img.width + x0 + x) * 4;
        for (let c = 0; c < 3; c++) img.data[i + c] = glow[c] * shade + (255 - glow[c] * shade) * page;
        img.data[i + 3] = 255;
      }
}

/** Which frame of `frames` a strip of `kind` shows at `now` (ms). */
export const frameAt = (kind: Kind, frames: number, now: number) => Math.floor(now / FRAME_MS[kind]) % Math.max(1, frames);

/** `lit`'s screens on `view` (given to it with its picture), each showing the frame of the moment of what its agent does (MotionsOf),
 *  drawn again as a frame changes; still on its first frame when the viewer asks for less motion. */
export function useScreens(view: PixelView | null, lit: Lit | null | undefined) {
  const motions = use(MotionsOf);
  const kinds = (lit?.screens ?? []).map((s) => screenKind(motions.get(s.key))).join(' ');
  useLayoutEffect(() => {
    if (!view || !lit?.screens.length) return;
    const each = kinds.split(' ') as Kind[];
    const still = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
    let [shown, frame] = ['', 0];
    const tick = () => {
      const now = still ? 0 : performance.now();
      const at = lit.screens.map((s, k) => {
        const strip = s.strips[each[k]];
        return [strip.x, frameAt(each[k], strip.frames, now) * s.box.h] as const;
      });
      const key = at.join(' ');
      if (key !== shown) {
        shown = key;
        view.frames(at);
      }
      if (!still) frame = requestAnimationFrame(tick);
    };
    tick();
    return () => cancelAnimationFrame(frame);
  }, [view, lit, kinds]);
}
