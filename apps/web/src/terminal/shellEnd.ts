// How a shell tab's window stands, as its open pane hears it (the run it was opened for, or its shell gone): kept per handle so the
// tab's icon in the tab bar reads what the pane below it heard.
import type { ByteTerminalView } from '@handline/client';
import { useSyncExternalStore } from 'react';

export type ShellEnd = { run: ByteTerminalView['run']; closed: boolean };

const ends = new Map<string, ShellEnd>();
const heard = new Set<() => void>();

/** Records what the pane of `handle` heard; a value equal to the last one tells no one. */
export function putShellEnd(handle: string, end: ShellEnd): void {
  const was = ends.get(handle);
  if (was && was.closed === end.closed && was.run === end.run) return;
  ends.set(handle, end);
  for (const h of heard) h();
}

/** Records that the window of `handle` is gone, found on opening its pane; the run last heard for it stays named. */
export function putShellGone(handle: string): ShellEnd {
  const end = { run: ends.get(handle)?.run ?? null, closed: true };
  putShellEnd(handle, end);
  return end;
}

const subscribe = (f: () => void) => {
  heard.add(f);
  return () => void heard.delete(f);
};

/** What the pane of `handle` last heard; null before it heard anything. */
export const useShellEnd = (handle: string | null): ShellEnd | null =>
  useSyncExternalStore(subscribe, () => (handle ? (ends.get(handle) ?? null) : null));

/** The run as the tab shows it: a window gone while its run still read running ended with no word of how, so it reads stopped. */
export const shownRun = (end: ShellEnd | null): ShellEnd['run'] =>
  end?.run && end.closed && end.run.state === 'running' ? { ...end.run, state: 'stopped' } : (end?.run ?? null);
