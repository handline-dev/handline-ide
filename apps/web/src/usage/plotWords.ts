// Where the words beside a chart's marks go, so none touches another, a mark or the now line. Pure.

/** About what a character of the words' size takes, and a word's height, in pixels. */
const CHAR = 6.8;
const LINE = 16;
/** From a mark's middle to its words. */
const BESIDE = 8;

/** A mark on the chart in pixels: its middle across, its top and bottom down, and its words. */
type WordMark = { x: number; top: number; bottom: number; text: string };
type Box = { left: number; right: number; top: number; bottom: number };

const touch = (a: Box, b: Box) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

/** Each mark's words: `left` and `top` of their box, in the free place nearest the mark: beside it, or beside a neighbour in the way, on its
 *  middle's line or one up or down; null with no free place. `now` is how far across the now line stands. */
export function placeWords({ marks, now, width, height }: { marks: readonly WordMark[]; now: number; width: number; height: number }) {
  const taken: Box[] = [
    { left: now - 3, right: now + 3, top: 0, bottom: height },
    ...marks.map((m) => ({ left: m.x - 3, right: m.x + 3, top: m.top, bottom: m.bottom })),
  ];
  return marks.map((m) => {
    const wide = m.text.length * CHAR;
    const middle = (m.top + m.bottom) / 2 - LINE / 2;
    const steps = Array.from({ length: Math.ceil(height / LINE) + 1 }, (_, i) => i * LINE);
    const tops = steps.flatMap((d) => (d ? [middle + d, middle - d] : [middle])).filter((top) => top >= 0 && top + LINE <= height);
    const lefts = [m, ...marks].flatMap((k) => [k.x + BESIDE, k.x - BESIDE - wide]).filter((left) => left >= 0 && left + wide <= width);
    const far = (p: Box) => Math.max(p.left - m.x, m.x - p.right, 0) + Math.abs(p.top - middle);
    const places = tops
      .flatMap((top) => lefts.map((left): Box => ({ left, right: left + wide, top, bottom: top + LINE })))
      .sort((a, b) => far(a) - far(b));
    const place = places.find((p) => !taken.some((t) => touch(p, t))) ?? null;
    if (place) taken.push(place);
    return place && { left: place.left, top: place.top };
  });
}
