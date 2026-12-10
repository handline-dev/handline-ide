// The changes the pin panel makes (HangPanel.tsx): hang a thing on a piece, take one down, and the founder's lock and share, each one
// office.change on the version read; a file or picture is uploaded first and hung by its attachment's id.
import { classify, sentence, useUploadImage, useWrite } from '@handline/app-data';
import { useEffect, useRef, useState } from 'react';
import { refusalOf } from '#src/town/arrange.ts';
import type { PinKind } from '#src/town/pins.ts';
import type { Held } from '#src/town/useArrange.ts';
import { toast } from '#src/ui/toast.tsx';

type Op =
  | { op: 'hang'; piece: string; pin: { kind: PinKind; ref: string; title?: string } }
  | { op: 'unhang'; piece: string; pin_id: string }
  | { op: 'lock' | 'unlock'; piece: string }
  | { op: 'share'; piece: string; on: boolean };

const whyOf = (e: unknown) => {
  const f = classify(e);
  return f.kind === 'refused' ? refusalOf(f.reason) : sentence(f) || 'No answer from Handline';
};

/** Hanging on `workspace`'s office as `held` holds it. */
export function useHang({ workspace, held }: { workspace: string; held: Held | null }) {
  const change = useWrite('office.change');
  const upload = useUploadImage();
  // What is on its way, by op, so its row shows it and it is not sent twice.
  const [busy, setBusy] = useState<string | null>(null);
  const mine = useRef(0);
  // The newest version read, so a hang sent after an upload is not based on the one read before it.
  const read = useRef(held?.version ?? 0);
  useEffect(() => {
    read.current = held?.version ?? 0;
  });

  /** Makes `op`; true once the daemon took it, false when refused (said in a toast). */
  const make = async (op: Op): Promise<boolean> => {
    if (!held || busy) return false;
    setBusy(JSON.stringify(op));
    try {
      const r = await change.mutateAsync({ workspace, base: Math.max(read.current, mine.current), ops: [op] });
      mine.current = Math.max(mine.current, r.version);
      return true;
    } catch (e) {
      toast(whyOf(e), { tone: 'warning' });
      return false;
    } finally {
      setBusy(null);
    }
  };

  return {
    busy,
    hang: (piece: string, pin: { kind: PinKind; ref: string; title?: string }) => make({ op: 'hang', piece, pin }),
    /** Uploads `file` and hangs it on `piece` as a file or a picture, named by its file name. */
    hangFile: async (piece: string, kind: 'file' | 'picture', file: File) => {
      setBusy(`upload:${piece}`);
      let id: string;
      try {
        id = (await upload({ file, name: file.name.slice(0, 128), mime: file.type || 'application/octet-stream' })).id;
      } catch {
        // attachment.put says its own failure.
        return false;
      } finally {
        setBusy(null);
      }
      return make({ op: 'hang', piece, pin: { kind, ref: id, title: file.name } });
    },
    unhang: (piece: string, pinId: string) => make({ op: 'unhang', piece, pin_id: pinId }),
    lock: (piece: string, on: boolean) => make({ op: on ? 'lock' : 'unlock', piece }),
    share: (piece: string, on: boolean) => make({ op: 'share', piece, on }),
  };
}
export type Hanging = ReturnType<typeof useHang>;
