// The pictures on an office's easels, read small and cut to what an easel's sheet shows of them: a cell of colour a block (hang.ts).
import { useAttachmentUrl } from '@handline/app-data';
import { useEffect, useEffectEvent, useState, type ReactNode } from 'react';
import type { Art, OfficeLayout } from '#src/town/offer.ts';

/** An easel's sheet in cells, 0.3 by 0.4 metres. */
const [COLS, ROWS] = [21, 28];
/** Colours are kept in steps of this, so a flat part of a picture is one block, not many. */
const STEP = 12;

/** `image` as an easel shows it, filling the sheet from its top, as a thumbnail does. */
function cellsOf(image: HTMLImageElement): number[][] | null {
  const canvas = Object.assign(document.createElement('canvas'), { width: COLS, height: ROWS });
  const pen = canvas.getContext('2d', { willReadFrequently: true });
  const [w, h] = [image.naturalWidth, image.naturalHeight];
  if (!pen || !w || !h) return null;
  const k = Math.min(w / COLS, h / ROWS);
  pen.fillStyle = 'white';
  pen.fillRect(0, 0, COLS, ROWS);
  pen.imageSmoothingQuality = 'high';
  pen.drawImage(image, (w - COLS * k) / 2, 0, COLS * k, ROWS * k, 0, 0, COLS, ROWS);
  const { data } = pen.getImageData(0, 0, COLS, ROWS);
  const step = (v: number) => Math.min(255, Math.round(v / STEP) * STEP);
  return Array.from({ length: ROWS }, (_, r) =>
    Array.from({ length: COLS }, (_, c) => {
      const i = (r * COLS + c) * 4;
      return (step(data[i]) << 16) | (step(data[i + 1]) << 8) | step(data[i + 2]);
    }),
  );
}

function ReadPicture({ id, onRead }: { id: string; onRead: (cells: number[][]) => void }) {
  const { url } = useAttachmentUrl(id, { thumb: true });
  const read = useEffectEvent(onRead);
  useEffect(() => {
    if (!url) return;
    let live = true;
    const image = new Image();
    image.onload = () => {
      const cells = live && cellsOf(image);
      if (cells) read(cells);
    };
    image.src = url;
    return () => void (live = false);
  }, [url]);
  return null;
}

/** The pictures on `layout`'s easels as read so far, whether that is all of them, and `readers`, which read them, to be drawn anywhere. */
export function useHungArt(layout: OfficeLayout | null): { art: Art; all: boolean; readers: ReactNode } {
  const [art, setArt] = useState<Art>({});
  const ids = new Set((layout?.pieces ?? []).flatMap((p) => (p.kind === 'easel' ? (p.pins ?? []).map((x) => x.ref) : [])));
  const readers = [...ids].map((id) => <ReadPicture key={id} id={id} onRead={(cells) => setArt((a) => ({ ...a, [id]: cells }))} />);
  return { art, all: [...ids].every((id) => id in art), readers };
}
