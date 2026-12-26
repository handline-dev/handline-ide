// A press whose end already holds is a result, not a failure: what the daemon said of it, kept while the view that pressed stays open.
import { RpcError } from '@handline/client';
import { useSyncExternalStore } from 'react';
import { isSettled } from '#src/errors.ts';

export type Settled = {
  /** The whole sentence to show as it is. */
  reason: string;
  /** True when it is the end this press asked for. */
  same: boolean;
  /** How it ended as it holds now (approved, rejected, removed, ended...). */
  outcome: string;
  /** The device it was settled on ("iPhone"), when the daemon says. */
  device: string | null;
  /** When this app heard it, an ISO time. */
  at: string;
};

/** What a settled refusal says, or null for any other error. */
export function settledOf(e: unknown): Settled | null {
  if (!isSettled(e) || !(e instanceof RpcError)) return null;
  const data = (e.data?.settled ?? {}) as { outcome?: unknown; same?: unknown; device?: unknown };
  return {
    reason: e.reason ?? e.message,
    same: data.same === true,
    outcome: typeof data.outcome === 'string' ? data.outcome : '',
    device: typeof data.device === 'string' && data.device ? data.device : null,
    at: new Date().toISOString(),
  };
}

const held = new Map<string, Settled>();
const subscribers = new Set<() => void>();
const emit = () => subscribers.forEach((s) => s());

/** Keeps `what` (a key for the thing the press was about) as settled. */
export function noteSettled(what: string, settled: Settled) {
  held.set(what, settled);
  emit();
}

/** The settled result held for `what`, or undefined. */
export const useSettled = (what: string): Settled | undefined =>
  useSyncExternalStore(
    (s) => {
      subscribers.add(s);
      return () => void subscribers.delete(s);
    },
    () => held.get(what),
  );

/** The key a prompt's settled answer is kept under. */
export const promptSettledKey = (daemon: string, agent: string, prompt: string) => `${daemon}:prompt:${agent}:${prompt}`;
