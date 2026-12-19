// A working agent typing, made from the one picture of its pose (dress.ts): facing us its hands lift off the keys in turn, and from
// behind its arms dip in turn, a pixel each. The parts are where the shared body's art (tools/sprites/people.py) has its hands and arms:
// redrawing those moves them.

const CELL_W = 48;

/** A part of a cell, in sheet pixels: left, top, width, height. */
type Part = readonly [number, number, number, number];

/** Each typing sheet's left and right parts that move and how far down (up when negative). A part lifted leaves the row under it empty,
 *  so the desk shows through; one dipped keeps its top row, so no gap opens at the shoulder. */
const MOVES: Record<string, { parts: readonly [Part, Part]; dy: number }> = {
  'type-front': {
    parts: [
      [19, 56, 6, 7],
      [25, 56, 6, 7],
    ],
    dy: -1,
  },
  'type-back': {
    parts: [
      [6, 47, 8, 9],
      [34, 47, 8, 9],
    ],
    dy: 1,
  },
};

/** The frames, a cell each: at rest, the left part moved, at rest, the right part moved (poses.ts FRAMES). */
const TAPS = [null, 0, null, 1] as const;

/** Pose sheet `name`'s one cell `one` as its typing frames, or `one` itself for a pose that does not type. */
export function tapped(name: string, one: HTMLCanvasElement): HTMLCanvasElement {
  const move = MOVES[name];
  if (!move) return one;
  const c = Object.assign(document.createElement('canvas'), { width: CELL_W * TAPS.length, height: one.height });
  const g = c.getContext('2d');
  if (!g) throw new Error('no 2d canvas');
  TAPS.forEach((tap, i) => {
    const at = i * CELL_W;
    g.drawImage(one, 0, 0, CELL_W, one.height, at, 0, CELL_W, one.height);
    if (tap === null) return;
    const [x, y, w, h] = move.parts[tap];
    g.clearRect(at + x, y + move.dy, w, h);
    if (move.dy < 0) g.clearRect(at + x, y + h + move.dy, w, -move.dy);
    g.drawImage(one, x, y, w, h, at + x, y + move.dy, w, h);
  });
  return c;
}
