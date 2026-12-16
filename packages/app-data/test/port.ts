// The port the tests give, in memory: what it opened, offered and freed is kept to be read, and `leave` is the app about to go.
import { beforeEach } from 'vitest';
import { givePort, type Port } from '#src/port.ts';

export const opened: string[] = [];
export const freed: string[] = [];
export const offers: { label: string; ms: number; undo: () => void; taken: boolean }[] = [];
export const kept = new Map<string, string>();
export const files = new Map<string, Blob>();
const leaving = new Set<() => void>();
export const leave = () => leaving.forEach((run) => run());

let made = 0;
const testPort: Port = {
  kept: {
    read: (name, fallback) => (kept.has(name) ? JSON.parse(kept.get(name)!) : fallback),
    write: (name, value) => void (value === undefined ? kept.delete(name) : kept.set(name, JSON.stringify(value))),
  },
  files: {
    put: async (key, file) => void files.set(key, file),
    get: async (key) => files.get(key),
    drop: async (key) => void files.delete(key),
    keys: async (prefix) => [...files.keys()].filter((k) => k.startsWith(prefix)),
  },
  picture: () => {
    const url = `picture:${++made}`;
    return { url, free: () => void freed.push(url) };
  },
  openUrl: (url) => void opened.push(url),
  onLeave: (run) => {
    leaving.add(run);
    return () => void leaving.delete(run);
  },
  onFront: () => () => {},
  offerUndo: (o) => {
    const offer = { ...o, taken: false };
    offers.push(offer);
    return () => void (offer.taken = true);
  },
};
givePort(testPort);

beforeEach(() => {
  for (const list of [opened, freed, offers]) list.length = 0;
  kept.clear();
  files.clear();
});
