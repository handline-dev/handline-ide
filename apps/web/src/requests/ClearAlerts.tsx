import { useWrite, why } from '@handline/app-data';
import type { PendingRequest } from '@handline/client';
import { CheckCheck } from 'lucide-react';
import { useEffect, useRef, useState, type RefObject } from 'react';
import { InCluster } from '#src/connection/clusters.tsx';
import { Button } from '#src/ui/Button.tsx';
import { toast } from '#src/ui/toast.tsx';
import { goneKey, useGoneAlerts } from '#src/requests/gone.tsx';

type Clearers = Map<string, () => Promise<unknown>>;

/** A daemon warning's id: what warning.dismiss takes. */
export function clearable(p: PendingRequest): string | null {
  return p.source === 'machine' && p.id ? p.id : null;
}

/** The Alerts header's Clear all: dismisses every alert its X would, in each cluster through that cluster's own write. */
export function ClearAlerts({ byCluster }: { byCluster: Map<string, string[]> }) {
  const clearers = useRef<Clearers>(new Map());
  const [busy, setBusy] = useState(false);
  const { hide, show } = useGoneAlerts();
  if (![...byCluster.values()].some((ids) => ids.length > 0)) return null;
  const clear = async () => {
    setBusy(true);
    const keys = [...byCluster].flatMap(([cluster, ids]) => ids.map((id) => goneKey(cluster, id)));
    hide(keys);
    const done = await Promise.allSettled([...clearers.current.values()].map((c) => c()));
    setBusy(false);
    const failed = done.find((d) => d.status === 'rejected');
    if (failed) show(keys);
    if (failed) toast(`Did not dismiss: ${why(failed.reason) || 'try again'}`, { tone: 'warning' });
  };
  return (
    <>
      {[...byCluster].map(([cluster, ids]) => (
        <InCluster key={cluster} id={cluster}>
          <Clearer cluster={cluster} ids={ids} into={clearers} />
        </InCluster>
      ))}
      <Button variant="ghost" size="sm" icon={<CheckCheck />} busy={busy} onClick={() => void clear()}>
        Clear all
      </Button>
    </>
  );
}

function Clearer({ cluster, ids, into }: { cluster: string; ids: string[]; into: RefObject<Clearers> }) {
  const dismiss = useWrite('warning.dismiss');
  const { mutateAsync } = dismiss;
  useEffect(() => {
    const all = into.current;
    all.set(cluster, () => Promise.all(ids.map((id) => mutateAsync({ id }))));
    return () => void all.delete(cluster);
  }, [cluster, ids, into, mutateAsync]);
  return null;
}
