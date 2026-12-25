// What the page gives the shared data layer in place of what a phone has (app-data's port.ts).
import type { FileData, Port } from '@handline/app-data/port';
import { Check, Info, Undo2 } from 'lucide-react';
import { createElement } from 'react';
import { dropFile, fileKeys, getFile, putFile } from '#src/persist/files.ts';
import { read, write } from '#src/persist/kv.ts';
import { blobOf } from '#src/ui/blob.ts';
import { toast } from '#src/ui/toast.tsx';

const listen = (on: [string, () => void][]) => {
  for (const [type, run] of on) window.addEventListener(type, run);
  return () => {
    for (const [type, run] of on) window.removeEventListener(type, run);
  };
};

export const webPort: Port = {
  legacyDraftKey: /^(.+):(proposal:\d+)$/,
  kept: { read, write },
  files: { put: putFile, get: getFile, drop: dropFile, keys: fileKeys },
  picture: (file: FileData) => {
    const url = URL.createObjectURL(blobOf(file));
    return { url, free: () => URL.revokeObjectURL(url) };
  },
  openUrl: (url) => void window.open(url, '_blank', 'noopener,noreferrer'),
  // A window that closes is gone before what pagehide sends has left it; beforeunload comes early enough. Pagehide is for a page that skips it.
  onLeave: (run) =>
    listen([
      ['beforeunload', run],
      ['pagehide', run],
    ]),
  onFront: (run) =>
    listen([
      ['focus', () => run(true)],
      ['blur', () => run(false)],
    ]),
  tellSettled: ({ reason, same }) =>
    toast(reason, { icon: createElement(same ? Check : Info, { size: 14, className: same ? 'text-success' : 'text-muted' }) }),
  offerUndo: ({ label, ms, undo }) => toast(label, { ms, action: { label: 'Undo', icon: createElement(Undo2), run: undo } }),
};
