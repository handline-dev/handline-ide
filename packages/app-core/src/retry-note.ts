// Why a screen cannot connect: each new reason, a first connect's too, is logged, and a reconnect failing past a normal restart is told
// once (a first connect has its own screen for that).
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
  let opened = false;
  client.onState((st) => {
    if (st === 'open') {
      opened = true;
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
    if (opened && now - since > QUIET_MS && !told) {
      told = true;
      tell();
    }
  });
}
