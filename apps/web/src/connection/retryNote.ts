// The page's side of a lost connection: what is logged (noteRetries), and a wake or the network coming back tries again at once.
import { noteRetries } from '@handline/app-core/devices';
import type { DaemonClient } from '@handline/client';
import { shell } from '#src/shell.ts';

/** Waking from sleep, or the network coming back, ends a reconnect's stalled try or long wait: it tries at once. */
export function retryOnWake(client: DaemonClient): () => void {
  const now = () => client.retryNow();
  window.addEventListener('online', now);
  const off = shell()?.onWake?.(now);
  return () => {
    window.removeEventListener('online', now);
    off?.();
  };
}

export const tellRetries = (client: DaemonClient) =>
  noteRetries(client, (reason) => void shell()?.note?.(`page reconnect failed: ${reason}`.replace(/[\r\n]+/g, ' ').slice(0, 500)));
