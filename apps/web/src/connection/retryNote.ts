// Why the page cannot reconnect: each new reason goes to daemon.log through the shell, and one that lasts past a normal restart is a toast.
import type { DaemonClient } from '@handline/client';
import { shell } from '#src/shell.ts';
import { toast } from '#src/ui/toast.tsx';

/** A daemon restart is usually back within this; a reason still failing past it is told. */
const QUIET_MS = 10_000;

export function noteRetries(client: DaemonClient): void {
  let since = 0;
  let logged = '';
  let told = '';
  client.onState((st) => {
    if (st === 'open') since = 0;
  });
  client.onRetry((reason) => {
    const now = Date.now();
    if (!since) since = now;
    if (reason !== logged) {
      logged = reason;
      void shell()?.note?.(`page reconnect failed: ${reason}`.replace(/[\r\n]+/g, ' ').slice(0, 500));
    }
    if (now - since > QUIET_MS && reason !== told) {
      told = reason;
      toast(`Reconnecting: ${reason}`, { tone: 'warning' });
    }
  });
}
