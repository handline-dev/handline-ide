// Where each file and line of the diff sits before it is drawn, so a jump to a file far down lands near it: a line is as high as
// the rows its text wraps to. A file's header is exact once drawn; this only has to be near.
import type { DiffRow } from '@handline/app-core/tasks';

const HEAD = 39.3;
const ROW = 18;
const PAD = 2.5; // a line measured 20.5 high on the phone

type Part = { data: DiffRow[] };

export function diffLayout(sections: Part[], columns: number) {
  const flat: { at: number; y: number; ends: number[] }[] = [];
  let y = 0;
  let count = 0;
  for (const x of sections) {
    const start = y;
    y += HEAD;
    const ends = x.data.map((r) => (y += PAD + ROW * Math.max(1, Math.ceil((r.text.length + 1) / columns))));
    flat.push({ at: count, y: start, ends });
    count += x.data.length + 2; // its header, its rows, its footer
  }
  const getItemLayout = (_: unknown, index: number) => {
    let lo = 0;
    let hi = flat.length - 1;
    while (lo < hi) {
      const mid = (lo + hi + 1) >> 1;
      if (flat[mid].at <= index) lo = mid;
      else hi = mid - 1;
    }
    const s = flat[lo];
    const row = index - s.at - 1; // -1: the header
    if (row < 0) return { length: HEAD, offset: s.y, index };
    if (row >= s.ends.length) return { length: 0, offset: s.ends.at(-1) ?? s.y + HEAD, index };
    const end = s.ends[row];
    const begin = row === 0 ? s.y + HEAD : s.ends[row - 1];
    return { length: end - begin, offset: begin, index };
  };
  return { getItemLayout };
}
