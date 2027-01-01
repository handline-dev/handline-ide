// The pictures on the office's easels, as data urls: the Town page loads no file outside itself.
import { useEffect, useEffectEvent, useState, type ReactNode } from 'react';
import { useAttachmentUrl } from '@handline/app-data';
import { blobAt, dataUriOf } from '#src/port.ts';
import type { Scene } from '#src/town/bridge.ts';

function ReadPicture({ id, onRead }: { id: string; onRead: (uri: string) => void }) {
  const { url } = useAttachmentUrl(id, { thumb: true });
  const read = useEffectEvent(onRead);
  useEffect(() => {
    if (!url) return;
    let live = true;
    void blobAt(url)
      .then(dataUriOf)
      .then((uri) => live && read(uri));
    return () => void (live = false);
  }, [url]);
  return null;
}

/** The pictures on `office`'s easels as read so far, and `readers`, which read them, to be drawn anywhere. */
export function useEaselPictures(office: Scene['office']): { pictures: Record<string, string>; readers: ReactNode } {
  const [pictures, setPictures] = useState<Record<string, string>>({});
  const pieces = office?.layout?.pieces ?? [];
  const ids = new Set(pieces.flatMap((p) => (p.kind === 'easel' ? (p.pins ?? []).map((pin) => pin.ref) : [])));
  const readers = [...ids].map((id) => <ReadPicture key={id} id={id} onRead={(uri) => setPictures((was) => ({ ...was, [id]: uri }))} />);
  return { pictures, readers };
}
