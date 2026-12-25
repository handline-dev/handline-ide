// What an app gives this package in place of a browser: its storage, its files, its page. Each app makes one and gives it once, before
// anything is drawn. An entry of its own, so a test can give one without loading the rest.

/** A file's bytes in the order they were read, and its type: each app makes of them what it draws or saves. */
export interface FileData {
  mime: string;
  parts: Uint8Array[];
}

/** An address a picture or a video can be drawn from. Whoever made it frees it: `free` is called once nothing draws it. */
export interface Picture {
  url: string;
  free: () => void;
}

export interface Port {
  /** Matches previously cluster-scoped composer keys, with cluster and box as the two captures. */
  legacyDraftKey?: RegExp;
  /** Small values kept on the device, by name; what cannot be read is the fallback, and undefined removes a value. */
  kept: {
    read: <T>(name: string, fallback: T) => T;
    write: <T>(name: string, value: T | undefined) => void;
  };
  /** Files kept on the device, by key; `keys` lists those under a prefix. */
  files: {
    put: (key: string, file: Blob) => Promise<void>;
    get: (key: string) => Promise<Blob | undefined>;
    drop: (key: string) => Promise<void>;
    keys: (prefix: string) => Promise<string[]>;
  };
  picture: (file: FileData) => Picture;
  /** Opens a web address outside the app. */
  openUrl: (url: string) => void;
  /** Calls `run` as the app is about to go (a window closing, a phone app put in the background), early enough for a send to leave; it
   *  may come more than once. The returned call stops it. */
  onLeave: (run: () => void) => () => void;
  /** Says when the person comes to the app (true) or looks elsewhere (false). */
  onFront: (run: (front: boolean) => void) => () => void;
  /** Says once, briefly, how a press already ended elsewhere (the daemon's own sentence); `same`: it is the end the press asked for. Absent where the screen does not say it yet. */
  tellSettled?: (said: { reason: string; same: boolean }) => void;
  /** Shows that a press can be taken back for `ms`; `undo` is its button. The returned call takes the offer away. */
  offerUndo: (offer: { label: string; ms: number; undo: () => void }) => () => void;
}

let given: Port | null = null;
export const givePort = (p: Port): void => void (given = p);
export function port(): Port {
  if (!given) throw new Error('givePort comes before anything that needs the app');
  return given;
}
