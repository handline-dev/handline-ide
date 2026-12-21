// The changes the pin panel (HangPanel.tsx) and hanging on the floor (HangHere.tsx) make: hang a thing on a piece or on a stand of its own,
// take one down, and the founder's lock and share, each an office change; a file or picture is uploaded first and hung by its attachment's id.
import { useOfficeChange, usePending, useUploadImage } from '@handline/app-data';
import { useState } from 'react';
import type { Square } from '#src/town/arrange.ts';
import { kindOfFile, type PinKind } from '#src/town/pins.ts';
import { whyOf } from '#src/town/useArrange.ts';
import { toast } from '#src/ui/toast.tsx';

type PinIn = { kind: PinKind; ref: string; title?: string };
/** A thing to hang: a site or a page of the app by its address, or a file still to upload. */
export type Thing = PinIn | File;
/** What `thing` hangs as. */
export const kindOfThing = (thing: Thing): PinKind => (thing instanceof File ? kindOfFile(thing.type) : thing.kind);

type Op =
  | { op: 'hang'; piece: string; pin: PinIn }
  | { op: 'hang'; at?: Square; pin: PinIn }
  | { op: 'unhang'; piece: string; pin_id: string }
  | { op: 'lock' | 'unlock'; piece: string }
  | { op: 'share'; piece: string; on: boolean };

/** Hanging on `workspace`'s office. */
export function useHang(workspace: string) {
  const change = useOfficeChange(workspace);
  const upload = useUploadImage();
  // An upload is several attachment.put calls in turn, with gaps between them, so no one write's pending spans it: it keeps its own flag.
  const [uploading, setUploading] = useState(false);
  const out = usePending('office.change');
  /** Whether `ref` is on its way to `piece`, as the change sent holds it. */
  const hanging = (piece: string, ref: string) =>
    out.some(
      (w) =>
        w.workspace === workspace &&
        w.ops.some((o) => o.op === 'hang' && o.piece === piece && (o as { pin?: { ref?: string } }).pin?.ref === ref),
    );

  /** Makes `ops` as one change; true once the daemon took it, false when refused (said in a toast). */
  const make = async (...ops: Op[]): Promise<boolean> => {
    try {
      await change(ops);
      return true;
    } catch (e) {
      toast(whyOf(e), { tone: 'warning' });
      return false;
    }
  };

  /** `file` uploaded, to hang as `kind` under its file name; null when that failed. */
  const uploaded = async (kind: PinKind, file: File): Promise<PinIn | null> => {
    try {
      const { id } = await upload({ file, name: file.name.slice(0, 128), mime: file.type || 'application/octet-stream' });
      return { kind, ref: id, title: file.name };
    } catch {
      // attachment.put says its own failure.
      return null;
    }
  };

  return {
    uploading,
    hanging,
    hang: (piece: string, pin: PinIn) => make({ op: 'hang', piece, pin }),
    /** Uploads `file` and hangs it on `piece` as a file or a picture, named by its file name. */
    hangFile: async (piece: string, kind: 'file' | 'picture', file: File) => {
      setUploading(true);
      const pin = await uploaded(kind, file);
      setUploading(false);
      return !!pin && make({ op: 'hang', piece, pin });
    },
    /** Hangs `thing` on `piece`. */
    hangOn: async (piece: string, thing: Thing) => {
      const pin = thing instanceof File ? await uploaded(kindOfThing(thing), thing) : thing;
      return !!pin && make({ op: 'hang', piece, pin });
    },
    /** Hangs each of `things` on a stand of its own in one change, by its square of `at`, or where the daemon picks. */
    hangUp: async (things: readonly Thing[], at: readonly (Square | undefined)[]) => {
      const pins = await Promise.all(things.map((t) => (t instanceof File ? uploaded(kindOfThing(t), t) : t)));
      const ops = pins.flatMap((pin, i): Op[] => (pin ? [{ op: 'hang', pin, ...(at[i] && { at: at[i] }) }] : []));
      return ops.length > 0 && make(...ops);
    },
    unhang: (piece: string, pinId: string) => make({ op: 'unhang', piece, pin_id: pinId }),
    lock: (piece: string, on: boolean) => make({ op: on ? 'lock' : 'unlock', piece }),
    share: (piece: string, on: boolean) => make({ op: 'share', piece, on }),
  };
}
export type Hanging = ReturnType<typeof useHang>;
