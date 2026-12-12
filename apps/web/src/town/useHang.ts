// The changes the pin panel makes (HangPanel.tsx): hang a thing on a piece, take one down, and the founder's lock and share, each an
// office change; a file or picture is uploaded first and hung by its attachment's id.
import { useOfficeChange, usePending, useUploadImage } from '@handline/app-data';
import { useState } from 'react';
import type { PinKind } from '#src/town/pins.ts';
import { whyOf } from '#src/town/useArrange.ts';
import { toast } from '#src/ui/toast.tsx';

type Op =
  | { op: 'hang'; piece: string; pin: { kind: PinKind; ref: string; title?: string } }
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

  /** Makes `op`; true once the daemon took it, false when refused (said in a toast). */
  const make = async (op: Op): Promise<boolean> => {
    try {
      await change([op]);
      return true;
    } catch (e) {
      toast(whyOf(e), { tone: 'warning' });
      return false;
    }
  };

  return {
    uploading,
    hanging,
    hang: (piece: string, pin: { kind: PinKind; ref: string; title?: string }) => make({ op: 'hang', piece, pin }),
    /** Uploads `file` and hangs it on `piece` as a file or a picture, named by its file name. */
    hangFile: async (piece: string, kind: 'file' | 'picture', file: File) => {
      setUploading(true);
      let id: string;
      try {
        id = (await upload({ file, name: file.name.slice(0, 128), mime: file.type || 'application/octet-stream' })).id;
      } catch {
        // attachment.put says its own failure.
        return false;
      } finally {
        setUploading(false);
      }
      return make({ op: 'hang', piece, pin: { kind, ref: id, title: file.name } });
    },
    unhang: (piece: string, pinId: string) => make({ op: 'unhang', piece, pin_id: pinId }),
    lock: (piece: string, on: boolean) => make({ op: on ? 'lock' : 'unlock', piece }),
    share: (piece: string, on: boolean) => make({ op: 'share', piece, on }),
  };
}
export type Hanging = ReturnType<typeof useHang>;
