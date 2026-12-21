import { beforeEach, expect, it, vi } from 'vitest';

const disk = vi.hoisted(() => new Set<string>());
vi.mock('react-native', () => ({ AppState: {}, Linking: {} }));
vi.mock('expo-sqlite/kv-store', () => ({ default: {} }));
vi.mock('#src/ui/toasts.ts', () => ({ show: () => () => undefined }));
vi.mock('expo-file-system', () => {
  class Entry {
    uri: string;
    constructor(...parts: (string | { uri: string })[]) {
      this.uri = parts.map((p) => (typeof p === 'string' ? p : p.uri)).join('/');
    }
    get exists() {
      return [...disk].some((f) => f === this.uri || f.startsWith(`${this.uri}/`));
    }
    create() {
      disk.add(this.uri);
    }
    delete() {
      for (const f of disk) if (f === this.uri || f.startsWith(`${this.uri}/`)) disk.delete(f);
    }
    writeSync() {}
  }
  return { Directory: Entry, File: Entry, Paths: { cache: 'cache', document: 'document' } };
});

/** The app started again: its modules fresh, the phone's files still there. */
const started = async () => {
  vi.resetModules();
  return (await import('#src/port.ts')).phonePort;
};
const png = { mime: 'image/png', parts: [new Uint8Array([1])] };

beforeEach(() => {
  disk.clear();
  vi.useFakeTimers();
});

it("never gives a picture the address one had in an earlier run of the app, and clears that run's files", async () => {
  const before = (await started()).picture(png).url;
  vi.advanceTimersByTime(1000);
  const port = await started();
  const after = [port.picture(png).url, port.picture(png).url];
  expect(new Set([before, ...after]).size).toBe(3);
  expect(disk.has(before)).toBe(false);
  expect(after.every((url) => disk.has(url))).toBe(true);
});
