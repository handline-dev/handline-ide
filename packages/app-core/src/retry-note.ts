// Why a screen cannot reconnect: each new reason is logged, and one failure that lasts past a normal restart is told once.
import type { DaemonClient } from '@handline/client';

/** A daemon restart is usually back within this; a reason still failing past it is told. */
const QUIET_MS = 10_000;

/** `log` takes each new reason; `tell` is called once for a connection still down past the quiet time. */
export function noteRetries(
  client: Pick<DaemonClient, 'onState' | 'onRetry'>,
  { log, tell }: { log: (reason: string) => void; tell: () => void },
): void {
  let since = 0;
  let logged = '';
  let told = false;
  client.onState((st) => {
    if (st === 'open') {
      since = 0;
      told = false;
    }
  });
  client.onRetry((reason) => {
    const now = Date.now();
    if (!since) since = now;
    if (reason !== logged) {
      logged = reason;
      log(reason);
    }
    if (now - since > QUIET_MS && !told) {
      told = true;
      tell();
    }
  });
}
