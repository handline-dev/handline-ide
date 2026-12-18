// A read that waits for a daemon the app cannot reach. The read itself only waits, so without this its screen draws a skeleton for as long
// as the connection is gone.
import { useStore, useSelected } from '@handline/app-react';
import { RpcError } from '@handline/client';

const CANNOT_REACH = new RpcError('transport', 'not connected');

type Read = { data: unknown; error: unknown; isError: boolean; refetch: () => Promise<unknown> };

/** `q`, or once the connection is lost (Store.lost) and `q` has nothing to show, `q` as failed: the screen draws its failed state, whose
 * Retry tries to connect at once. It is itself again when the connection is back. `wanted`: the view asked for the read. */
export function useOrLost<Q extends Read>(q: Q, { wanted }: { wanted: boolean }): Q {
  const { client } = useStore();
  const lost = useSelected((s) => s.lost);
  if (!lost || !wanted || q.data !== undefined || q.isError) return q;
  const refetch = () => {
    client.retryNow();
    return q.refetch();
  };
  return { ...q, status: 'error', error: CANNOT_REACH, isError: true, isPending: false, isLoading: false, refetch };
}
