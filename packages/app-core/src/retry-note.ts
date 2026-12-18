// Why a screen cannot connect: each new reason, a first connect's too, is logged once. What the person sees of it is the bar's to say.
import type { DaemonClient } from '@handline/client';

/** `log` takes each new reason. */
export function noteRetries(client: Pick<DaemonClient, 'onRetry'>, log: (reason: string) => void): void {
  let logged = '';
  client.onRetry((reason) => {
    if (reason === logged) return;
    logged = reason;
    log(reason);
  });
}
