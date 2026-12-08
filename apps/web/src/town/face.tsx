// A person's face for a tab or a card: the head of their figure walking toward the viewer, dressed as their office draws them (dress.ts),
// so a face and a figure are one picture.
import { useEffect, useState } from 'react';
import { DIR, dressed, UP } from '#src/town/dress.ts';

const SHEET = `${DIR}walk-front.png`;
/** In the sheet's first 48x80 cell: the whole head's middle column and side (every look's head layer lies within them), and the square
 *  round the face, from the hair over the brow to the chin, that reads at a tab's size. */
const HEAD_MID = 23.5;
const HEAD_SIDE = 31;
const FACE: [number, number, number] = [14, 27, 20];

type Head = { url: string; top: number };
const heads = new Map<number, Promise<Head>>();
/** The heads made so far, so a face mounted after its look is made draws at once. */
const made = new Map<number, Head>();

/** Look `look`'s dressed first cell as an image, and the top row of its head. */
function headOf(look: number): Promise<Head> {
  let head = heads.get(look);
  if (!head) {
    head = dressed(SHEET, look).then((sheet) => {
      const [w, h] = [48 * UP, 80 * UP];
      const cell = document.createElement('canvas');
      [cell.width, cell.height] = [w, h];
      const g = cell.getContext('2d');
      if (!g) throw new Error('no 2d canvas');
      g.drawImage(sheet, 0, 0, w, h, 0, 0, w, h);
      const alpha = g.getImageData(0, 0, w, h).data;
      let top = 0;
      while (top < h && !rowInked(alpha, w, top)) top += 1;
      const done = { url: cell.toDataURL(), top: Math.floor(top / UP) };
      made.set(look, done);
      return done;
    });
    head.catch(() => heads.delete(look));
    heads.set(look, head);
  }
  return head;
}

const rowInked = (px: Uint8ClampedArray, w: number, y: number) => {
  for (let x = 0; x < w; x++) if (px[(y * w + x) * 4 + 3]) return true;
  return false;
};

/** `whole`: the whole head, not only the face a tab's small mark has room for. */
export function Face({ row, size = 16, whole = false }: { row: number; size?: number; whole?: boolean }) {
  const [head, setHead] = useState<{ row: number; head: Head } | null>(() => {
    const h = made.get(row);
    return h ? { row, head: h } : null;
  });
  useEffect(() => {
    let live = true;
    headOf(row).then(
      (h) => live && setHead({ row, head: h }),
      (e: unknown) => console.error('town face', e),
    );
    return () => {
      live = false;
    };
  }, [row]);
  const shown = head?.row === row ? head.head : (made.get(row) ?? null);
  const [x, y, side] = whole ? [HEAD_MID - HEAD_SIDE / 2, (shown?.top ?? 0) - 1, HEAD_SIDE] : FACE;
  return (
    <svg width={size} height={size} viewBox={`${x * UP} ${y * UP} ${side * UP} ${side * UP}`} className="shrink-0 rounded-sm" aria-hidden>
      {shown && <image href={shown.url} width={48 * UP} height={80 * UP} />}
    </svg>
  );
}
