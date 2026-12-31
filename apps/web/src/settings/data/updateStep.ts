// Where a machine's update stands: downloading, updating or restarting, from this Mac's own shell or node.status. One run only goes
// forward, so the page keeps the furthest step it showed of each machine.
import type { ShellUpdate } from '@handline/app-core/shared';

const ORDER = ['downloading', 'updating', 'restarting'] as const;

/** `share` is how far the download is, 0 to 1, when known; past it, 1. */
export interface Stage {
  phase: (typeof ORDER)[number];
  share: number | undefined;
}

/** This Mac's own app, undefined while it does not download or install one. A build's own steps are all Updating. */
export function shellStage(u: ShellUpdate | null): Stage | undefined {
  if (u?.phase !== 'preparing') return undefined;
  if (u.step === 'Downloading') return { phase: 'downloading', share: u.fraction };
  if (u.step === 'Restarting') return { phase: 'restarting', share: 1 };
  return { phase: 'updating', share: u.step === 'Checking' ? 1 : undefined };
}

/** Another machine, from node.status. */
export function nodeStage(n: { phase: string; fraction?: number } | null | undefined): Stage | undefined {
  if (!n) return undefined;
  if (n.phase === 'installing') return { phase: 'updating', share: 1 };
  if (n.phase === 'restarting') return { phase: 'restarting', share: 1 };
  return { phase: 'downloading', share: n.fraction };
}

/** Asked, with no word of it yet. */
export const ASKED: Stage = { phase: 'downloading', share: undefined };

/** The later of the step kept and the step said now; within one step, the larger share. */
export function further(kept: Stage | undefined, now: Stage): Stage {
  if (!kept) return now;
  const ahead = ORDER.indexOf(now.phase) - ORDER.indexOf(kept.phase);
  if (ahead !== 0) return ahead > 0 ? now : kept;
  return (now.share ?? -1) >= (kept.share ?? -1) ? now : kept;
}
