// A person's face for a tab or a card: the head of their figure walking toward the viewer, dressed as their office draws them (dress.ts),
// so a face and a figure are one picture.
import type { AgentLook } from '@handline/client';
import { useEffect, useState } from 'react';
import { DIR, dressed, UP } from '#src/town/dress.ts';
import { HEADS } from '#src/town/figures.gen.ts';
import { headOf, lookKey } from '#src/town/sheet.ts';

const SHEET = `${DIR}walk-front.png`;
/** How much of its head's size the square round a face takes, from the hair over the brow to the chin: what reads at a tab's size. */
const FACE_PART = 0.72;

const heads = new Map<string, Promise<string>>();
/** The heads made so far, so a face mounted after its look is made draws at once. */
const made = new Map<string, string>();

/** Look `look`'s first cell walking toward the viewer, as an image url. */
function pictureOf(look: AgentLook): Promise<string> {
  const key = lookKey(look);
  let head = heads.get(key);
  if (!head) {
    head = dressed(SHEET, look).then((sheet) => {
      const [w, h] = [48 * UP, 80 * UP];
      const cell = document.createElement('canvas');
      [cell.width, cell.height] = [w, h];
      const g = cell.getContext('2d');
      if (!g) throw new Error('no 2d canvas');
      g.drawImage(sheet, 0, 0, w, h, 0, 0, w, h);
      const url = cell.toDataURL();
      made.set(key, url);
      return url;
    });
    head.catch(() => heads.delete(key));
    heads.set(key, head);
  }
  return head;
}

/** The square, in sheet pixels, round look `look`'s whole head with a pixel to spare, or `whole` false round its face, down to the chin. */
export function faceSquare(look: AgentLook, { whole }: { whole: boolean }): [number, number, number] {
  const [l, t, r, b] = HEADS[headOf(look)];
  const [mid, side] = [(l + r) / 2, Math.max(r - l, b - t)];
  if (whole) return [mid - side / 2 - 1, t - 1, side + 2];
  const face = Math.round(side * FACE_PART);
  return [mid - face / 2, b - face, face];
}

/** `whole`: the whole head, not only the face a tab's small mark has room for. */
export function Face({ look: { head, top, bottom, kind }, size = 16, whole = false }: { look: AgentLook; size?: number; whole?: boolean }) {
  const key = lookKey({ head, top, bottom, kind });
  const [drawn, setDrawn] = useState<{ key: string; url: string } | null>(() => {
    const url = made.get(key);
    return url ? { key, url } : null;
  });
  useEffect(() => {
    let live = true;
    pictureOf({ head, top, bottom, kind }).then(
      (url) => live && setDrawn({ key, url }),
      (e: unknown) => console.error('town face', e),
    );
    return () => {
      live = false;
    };
  }, [key, head, top, bottom, kind]);
  const shown = drawn?.key === key ? drawn.url : (made.get(key) ?? null);
  const [x, y, side] = faceSquare({ head, top, bottom }, { whole });
  return (
    <svg width={size} height={size} viewBox={`${x * UP} ${y * UP} ${side * UP} ${side * UP}`} className="shrink-0 rounded-sm" aria-hidden>
      {shown && <image href={shown} width={48 * UP} height={80 * UP} />}
    </svg>
  );
}
