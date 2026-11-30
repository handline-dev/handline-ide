// A person's download in a web tab goes to their Downloads folder with no dialog, as a browser's does, and the window says so. An
// agent cannot download in a web tab: the endpoint refuses setting where downloads go.
import { existsSync } from 'node:fs';
import { basename, extname, join } from 'node:path';

/** The first name in dir not taken: name, then "name (1).ext", "name (2).ext"... A name with a path in it keeps its last part. */
export function freeName(dir: string, name: string, taken: (path: string) => boolean = existsSync): string {
  const base = basename(name.replaceAll('\\', '/')).replace(/^\.+/, '') || 'download';
  const ext = extname(base);
  const stem = base.slice(0, base.length - ext.length);
  let path = join(dir, base);
  for (let n = 1; taken(path); n++) path = join(dir, `${stem} (${n})${ext}`);
  return path;
}

/** The part of a download (Electron's DownloadItem) this uses. */
export interface Download {
  getFilename(): string;
  setSavePath(path: string): void;
  once(event: 'done', listener: (e: unknown, state: 'completed' | 'cancelled' | 'interrupted') => void): unknown;
}

/** Saves each download into dir and tells what came of it: its file name, and whether it was saved. */
export function saveInto(dir: () => string, told: (name: string, ok: boolean) => void) {
  const going = new Set<string>(); // not on disk until done
  return (_e: unknown, item: Download) => {
    const path = freeName(dir(), item.getFilename(), (p) => going.has(p) || existsSync(p));
    going.add(path);
    item.setSavePath(path);
    item.once('done', (_d, state) => {
      going.delete(path);
      if (state !== 'cancelled') told(basename(path), state === 'completed');
    });
  };
}
