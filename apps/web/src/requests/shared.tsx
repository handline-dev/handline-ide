// The founder's requests across every cluster, read once at the app's top, outside any pane's cluster: the Requests row, the Alerts bell and the
// Requests tab both read this one copy, so their numbers cannot drift apart.
import { useShareAsks } from '#src/requests/ShareAskRows.tsx';
import { useStore } from '@handline/app-react';
import { toast } from '#src/ui/toast.tsx';
import { aboutOf, useWarningAction } from '#src/requests/warningAction.tsx';
import { useRefs } from '#src/ui/refs.tsx';
import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';
import { Across, type Of } from '#src/connection/clusters.tsx';
import { useRequests } from '@handline/app-data';
import { sumNeeds } from '@handline/app-core/shared';

export type AllRequests = Of<ReturnType<typeof useRequests>>[];

const Ctx = createContext<AllRequests | null>(null);

const sig = (r: ReturnType<typeof useRequests>) => [
  r.loaded,
  r.failed,
  r.turn,
  r.alerts,
  r.running,
  r.later,
  r.decided,
  r.ended,
  r.inProgress,
  r.decidedMore,
  r.count,
  r.by,
  r.workspaces,
  r.unseen,
];

export function RequestsAcross({ children }: { children: ReactNode }) {
  const [all, setAll] = useState<AllRequests | null>(null);
  return (
    <>
      <Across hook={useRequests} sig={sig}>
        {(a) => <Put all={a} set={setAll} />}
      </Across>
      <NoticeToasts />
      <Ctx.Provider value={all}>{children}</Ctx.Provider>
    </>
  );
}

/** A daemon notice shows once, as a toast, when its for_you event arrives. */
function NoticeToasts() {
  const { client } = useStore();
  const refs = useRefs();
  const actionOf = useWarningAction();
  useEffect(
    () =>
      client.onEvent((e) => {
        if (e.type !== 'for_you.opened') return;
        const item = (e.data as { item?: { kind: string; id: string; title: string; machine?: string } }).item;
        if (item?.kind === 'machine')
          toast(refs(item.title), { tone: 'warning', action: actionOf(aboutOf(item.id, item.title, item.machine)) ?? undefined });
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps -- actionOf is remade each render and reads only global stores
    [client, refs],
  );
  return null;
}

function Put({ all, set }: { all: AllRequests; set: (a: AllRequests) => void }) {
  useEffect(() => set(all), [all, set]);
  return null;
}

/** Every cluster's requests, this Mac's first; null until this Mac's have been read once. */
export const useAllRequests = () => useContext(Ctx);

/** The one number of what waits on the founder, the daemon's count summed over clusters; every surface shows it. */
export function useTurnCount(): number {
  const asks = useShareAsks().length;
  return (useAllRequests() ?? []).reduce((n, a) => n + a.data.count, asks);
}

/** That count by what each row asks, summed over clusters. */
export function useTurnByNeed() {
  const asks = useShareAsks().length;
  const by = sumNeeds((useAllRequests() ?? []).map((a) => a.data.by));
  return { ...by, approval: by.approval + asks };
}

/** A finished request the founder has not opened yet, in any cluster: the Requests row's dot. */
export const useRequestsUnseen = () => (useAllRequests() ?? []).some((a) => a.data.unseen > 0);
