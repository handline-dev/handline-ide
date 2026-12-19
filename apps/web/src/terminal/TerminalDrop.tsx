// Files dropped on a shell or command window are copied to the window's machine (attachment.put, destination drop) and the paths
// they got there are typed, single-quoted, a space after.
import { useUploadDrop } from '@handline/app-data';
import type { DragEvent } from 'react';
import { carriesFiles } from '#src/ui/fileDrop.tsx';
import { useDropTarget } from '#src/ui/dropTarget.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

const quote = (path: string) => `'${path.replaceAll("'", "'\\''")}'`;

/** `terminal`: the window's handle; `type` sends text to it as typed. */
export function useTerminalDrop(terminal: string | undefined, type: (text: string) => void) {
  const upload = useUploadDrop();
  const send = async (files: File[]) => {
    if (!terminal) return;
    try {
      const paths: string[] = [];
      for (const f of files) paths.push(await upload({ terminal, file: f, name: f.name, mime: f.type || 'application/octet-stream' }));
      if (paths.length) type(`${paths.map(quote).join(' ')} `);
    } catch (e) {
      toastFailed('Drop', e);
    }
  };
  return useDropTarget({
    accepts: (e: DragEvent) => !!terminal && carriesFiles(e),
    dropEffect: 'copy',
    onDrop: (e) => void send([...e.dataTransfer.files]),
  }).handlers;
}
