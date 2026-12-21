// What the phone gives the shared data layer in place of a browser (app-data's port.ts).
import { AppState, Linking } from 'react-native';
import { Directory, File, Paths } from 'expo-file-system';
import Storage from 'expo-sqlite/kv-store';
import type { FileData, Port } from '@handline/app-data/port';
import { show } from '#src/ui/toasts.ts';

const read = <T>(name: string, fallback: T): T => {
  try {
    const text = Storage.getItemSync(name);
    return text === null ? fallback : (JSON.parse(text) as T);
  } catch {
    return fallback;
  }
};
const write = (name: string, value: unknown) => {
  if (value === undefined) Storage.removeItemSync(name);
  else Storage.setItemSync(name, JSON.stringify(value));
};

const kept = new Directory(Paths.document, 'kept');
const keptFile = (key: string) => new File(kept, encodeURIComponent(key));

export const dataUriOf = (blob: Blob) =>
  new Promise<string>((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result));
    r.onerror = () => reject(r.error ?? new Error('cannot read the file'));
    r.readAsDataURL(blob);
  });

/** A file on the phone as a Blob. Over XMLHttpRequest: its Blob is React Native's own, which FileReader reads in slices for an upload. */
export const blobAt = (uri: string) =>
  new Promise<Blob>((resolve, reject) => {
    const x = new XMLHttpRequest();
    x.onload = () => resolve(x.response as Blob);
    x.onerror = () => reject(new Error('cannot read the file'));
    x.responseType = 'blob';
    x.open('GET', uri);
    x.send();
  });

const drawn = new Directory(Paths.cache, 'drawn');
/** Of this run of the app: expo-image keeps what it drew by address on disk, so an address is never used again for another picture. */
const run = Date.now();
let made = 0;
/** `file` as a file of the cache folder, named `name` for whoever it is shared with. The first one clears the last run's. */
export function cacheFile(file: FileData, name: string): File {
  if (!made && drawn.exists) drawn.delete();
  const folder = new Directory(drawn, `${run}-${++made}`);
  folder.create({ intermediates: true, idempotent: true });
  const out = new File(folder, name.replace(/[/\\]/g, '_'));
  const bytes = new Uint8Array(file.parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of file.parts) {
    bytes.set(p, at);
    at += p.length;
  }
  out.create({ overwrite: true });
  out.writeSync(bytes);
  return out;
}

const leaving = new Set<() => void>();
/** Sends what still waits for its Undo time, before another cluster is shown. */
export const leaveNow = () => leaving.forEach((run) => run());

/** AVFoundation reads a file's type from its extension: these types' subtype is not it. */
const EXTENSIONS: Record<string, string> = { 'audio/mpeg': 'mp3', 'audio/mp4': 'm4a' };

export const phonePort: Port = {
  legacyDraftKey: /^([a-f0-9]{16})\/(.+)$/,
  kept: { read, write },
  files: {
    put: async (key, blob) => {
      kept.create({ intermediates: true, idempotent: true });
      const f = keptFile(key);
      f.create({ overwrite: true });
      await f.write((await dataUriOf(blob)).replace(/^data:[^,]*,/, ''), { encoding: 'base64' });
    },
    get: async (key) => {
      const f = keptFile(key);
      return f.exists ? blobAt(f.uri) : undefined;
    },
    drop: async (key) => {
      const f = keptFile(key);
      if (f.exists) f.delete();
    },
    keys: async (prefix) =>
      kept.exists
        ? kept
            .list()
            .map((f) => decodeURIComponent(f.name))
            .filter((k) => k.startsWith(prefix))
        : [],
  },
  picture: (file) => {
    const f = cacheFile(file, `picture.${EXTENSIONS[file.mime] ?? file.mime.split('/')[1] ?? 'bin'}`);
    return { url: f.uri, free: () => f.exists && f.parentDirectory.delete() };
  },
  openUrl: (url) => void Linking.openURL(url),
  onLeave: (run) => {
    const sub = AppState.addEventListener('change', (s) => s === 'background' && run());
    leaving.add(run);
    return () => {
      leaving.delete(run);
      sub.remove();
    };
  },
  onFront: (run) => {
    const sub = AppState.addEventListener('change', (s) => s !== 'inactive' && run(s === 'active'));
    return () => sub.remove();
  },
  // app-data closes the offer itself once its time is over.
  offerUndo: ({ label, undo }) => {
    const close = show({
      label,
      undo: () => {
        close();
        undo();
      },
    });
    return close;
  },
};
