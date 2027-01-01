// The pictures on an office's easels, read small (hungCells.tsx).
import { useAttachmentUrl } from '@handline/app-data';
import { useState, type ReactNode } from 'react';
import { ReadCells } from '#src/town/hungCells.tsx';
import type { Art, OfficeLayout } from '#src/town/offer.ts';

function ReadPicture({ id, onRead }: { id: string; onRead: (cells: number[][]) => void }) {
  const { url } = useAttachmentUrl(id, { thumb: true });
  return url ? <ReadCells url={url} onRead={onRead} /> : null;
}

/** The pictures on `layout`'s easels as read so far, whether that is all of them, and `readers`, which read them, to be drawn anywhere. */
export function useHungArt(layout: OfficeLayout | null): { art: Art; all: boolean; readers: ReactNode } {
  const [art, setArt] = useState<Art>({});
  const ids = new Set((layout?.pieces ?? []).flatMap((p) => (p.kind === 'easel' ? (p.pins ?? []).map((x) => x.ref) : [])));
  const readers = [...ids].map((id) => <ReadPicture key={id} id={id} onRead={(cells) => setArt((a) => ({ ...a, [id]: cells }))} />);
  return { art, all: [...ids].every((id) => id in art), readers };
}
