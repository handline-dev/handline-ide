// The names under an office's desks, laid out so none covers another: a bench's desks stand closer than a long name is wide, so a name
// that would run into the one before it drops to a second line, and one wider than two desks is cut short with an ellipsis.

/** A label centred on x with its top at y, `text` as it is written. */
export type Placed<T> = { item: T; x: number; y: number; text: string; lead?: number; tail?: string };

/** How much of a name's height its second line drops. */
export const LINE = 1.35;
/** The space kept between two names on a line, as a share of the font. */
const GAP = 0.5;

/** Lays out labels of `font` size, each centred at its x under its seat, or with `up` over its sitter, its second line above the first;
 *  `width` measures a text, `lead` is room a label takes before its text (a badge), `after` room it keeps right of it (a mark beside
 *  the name), and `tail` the end of its text a cut keeps. Labels whose tops are within a font of each other share a row. */
export function lineUp<T>(
  labels: { item: T; x: number; y: number; text: string; up?: boolean; lead?: number; after?: number; tail?: string }[],
  font: number,
  width: (text: string) => number,
) {
  const out: Placed<T>[] = [];
  const rows: (typeof labels)[] = [];
  for (const l of [...labels].sort((a, b) => a.y - b.y)) {
    const row = rows.find((r) => Math.abs(r[0].y - l.y) < font);
    if (row) row.push(l);
    else rows.push([l]);
  }
  const gap = font * GAP;
  const size = (l: (typeof labels)[number]) => width(l.text) + (l.lead ?? 0);
  const clear = (left?: (typeof labels)[number], right?: (typeof labels)[number]) =>
    !left || !right || right.x - left.x >= (size(left) + size(right)) / 2 + (left.after ?? 0) + gap;
  for (const row of rows) {
    row.sort((a, b) => a.x - b.x);
    // Where each line's last name ends.
    const ends = [-Infinity, -Infinity];
    for (const [i, l] of row.entries()) {
      // No wider than reaches halfway to the seat after next, so two lines always have room for every name; whole all the same
      // when it clears the names of both seats after next, which share its line, even with those whole.
      const near = Math.min(l.x - (row[i - 1]?.x ?? -Infinity), (row[i + 1]?.x ?? Infinity) - l.x);
      const lead = l.lead ?? 0;
      const free = clear(row[i - 2], l) && clear(l, row[i + 2]);
      const whole = free ? l.text : cut(l, 2 * near - gap - lead, width);
      const w = width(whole) + lead;
      const line = ends.findIndex((end) => end + gap <= l.x - w / 2);
      if (line >= 0) {
        ends[line] = l.x + w / 2 + (l.after ?? 0);
        out.push({ ...l, y: l.y + (l.up ? -1 : 1) * line * font * LINE, text: whole });
        continue;
      }
      // Seats closer on one side than the other: the line that ends first takes it, cut to fit after its last name.
      const k = ends[0] <= ends[1] ? 0 : 1;
      const text = cut({ text: whole, tail: l.tail }, 2 * (l.x - ends[k] - gap) - lead, width);
      ends[k] = l.x + (width(text) + lead) / 2 + (l.after ?? 0);
      out.push({ ...l, y: l.y + (l.up ? -1 : 1) * k * font * LINE, text });
    }
  }
  return out;
}

/** The longest start of a text, with an ellipsis, then its `tail`, no wider than `room`; at least its first letter, or with a tail
 *  that leaves no room for two, the tail alone, cut as any text. */
export function cut(label: string | { text: string; tail?: string }, room: number, width: (text: string) => number): string {
  const { text, tail = '' } = typeof label === 'string' ? { text: label } : label;
  if (width(text) <= room) return text;
  // Cut down to the tail already, it is cut as any text.
  const kept = text.length > tail.length && text.endsWith(tail) ? tail : '';
  const letters = [...text.slice(0, text.length - kept.length)];
  const first = (n: number) => `${letters.slice(0, n).join('')}…${kept}`;
  for (let n = letters.length - 1; n > 1; n--) if (width(first(n)) <= room) return first(n);
  return kept ? cut(kept.trim(), room, width) : first(1);
}
