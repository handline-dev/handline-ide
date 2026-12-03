// A person's face for a tab: the head of their front-facing figure on the town's people sheet (people.ts), as their office draws them.
import { PEOPLE_SHEET, SHEET } from '#src/town/sheet.ts';

/** The sheet's column of the figure walking toward the viewer, and per person the square (x, y, side) round its face in a cell, brow to
 *  chin, so even a face under a big head of dark hair reads at a tab's size, and the square round the whole head, hair and chin, for a
 *  face drawn large enough to show it. Measured on the sheet. */
const FRONT = 2;
const HEADS: { whole: [number, number, number]; face: [number, number, number] }[] = [
  { whole: [23, 36, 99], face: [37, 64, 71] },
  { whole: [18, 15, 111], face: [33, 46, 80] },
  { whole: [12, 21, 123], face: [29, 55, 89] },
  { whole: [21, 36, 105], face: [35, 65, 76] },
  { whole: [27, 27, 93], face: [40, 53, 67] },
  { whole: [27, 45, 93], face: [40, 71, 67] },
  { whole: [33, 60, 78], face: [44, 82, 56] },
  { whole: [27, 42, 90], face: [40, 67, 65] },
  { whole: [33, 57, 81], face: [44, 80, 58] },
  { whole: [29, 45, 87], face: [41, 69, 63] },
  { whole: [33, 54, 81], face: [44, 77, 58] },
  { whole: [27, 39, 93], face: [40, 65, 67] },
  { whole: [30, 57, 84], face: [42, 81, 60] },
  { whole: [23, 39, 99], face: [37, 67, 71] },
  { whole: [27, 27, 93], face: [40, 53, 67] },
  { whole: [33, 63, 78], face: [44, 85, 56] },
  { whole: [30, 60, 84], face: [42, 84, 60] },
  { whole: [27, 45, 90], face: [40, 70, 65] },
  { whole: [33, 51, 81], face: [44, 74, 58] },
  { whole: [27, 48, 93], face: [40, 74, 67] },
  { whole: [21, 27, 105], face: [35, 56, 76] },
  { whole: [33, 51, 81], face: [44, 74, 58] },
  { whole: [29, 51, 87], face: [41, 75, 63] },
  { whole: [18, 27, 111], face: [33, 58, 80] },
  { whole: [12, 3, 123], face: [29, 37, 89] },
];

/** `whole`: the whole head, not only the face a tab's small mark has room for. */
export function Face({ row, size = 16, whole = false }: { row: number; size?: number; whole?: boolean }) {
  const [cw, ch] = SHEET.cell;
  const [x, y, side] = whole ? HEADS[row].whole : HEADS[row].face;
  return (
    <svg
      width={size}
      height={size}
      viewBox={`${FRONT * cw + x} ${row * ch + y} ${side} ${side}`}
      className="shrink-0 rounded-sm"
      aria-hidden
    >
      <image href={PEOPLE_SHEET} width={SHEET.size[0]} height={SHEET.size[1]} />
    </svg>
  );
}
