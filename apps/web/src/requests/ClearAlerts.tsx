import { useWrite } from '@handline/app-data';
import type { PendingRequest } from '@handline/client';
import { CheckCheck } from 'lucide-react';
import { useEffect, useRef, type RefObject } from 'react';
import { InCluster } from '#src/connection/clusters.tsx';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';

type Clearers = Map<string, () => void>;

/** A daemon warning's id: what warning.dismiss takes. */
export function clearable(p: PendingRequest): string | null {
  return p.source === 'machine' && p.id ? p.id : null;
}

/** The Alerts header's Clear all: dismisses every alert its X would, in each cluster through that cluster's own write, and the app's
 * `own` rows. */
export function ClearAlerts({ byCluster, own }: { byCluster: Map<string, string[]>; own: (() => void)[] }) {
  const clearers = useRef<Clearers>(new Map());
  const lost = useLost();
  if (!own.length && ![...byCluster.values()].some((ids) => ids.length > 0)) return null;
  // A refusal is said by the write.
  const clear = () => {
    for (const c of clearers.current.values()) c();
    for (const dismiss of own) dismiss();
  };
  return (
    <>
      {[...byCluster].map(([cluster, ids]) => (
        <InCluster key={cluster} id={cluster}>
          <Clearer cluster={cluster} ids={ids} into={clearers} />
        </InCluster>
      ))}
      <Button variant="ghost" size="sm" icon={<CheckCheck />} disabled={lost} onClick={clear}>
        Clear all
      </Button>
    </>
  );
}

function Clearer({ cluster, ids, into }: { cluster: string; ids: string[]; into: RefObject<Clearers> }) {
  const dismiss = useWrite('warning.dismiss');
  const { mutate } = dismiss;
  const lost = useLost();
  useEffect(() => {
    const all = into.current;
    if (lost) return;
    all.set(cluster, () => ids.forEach((id) => mutate({ id })));
    return () => void all.delete(cluster);
  }, [cluster, ids, into, mutate, lost]);
  return null;
}
