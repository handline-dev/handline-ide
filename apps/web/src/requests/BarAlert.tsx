// A new daemon alert in the bottom bar, just left of the bell: its words, its one action and a dismiss.
import { X } from 'lucide-react';
import type { PendingRequest } from '@handline/client';
import { useNameOf, useRead, useWrite } from '@handline/app-data';
import { InCluster } from '#src/connection/clusters.tsx';
import { useLost } from '#src/connection/lost.ts';
import { newAlerts, putAway } from '#src/requests/newAlerts.ts';
import { useAllRequests } from '#src/requests/shared.tsx';
import { useWarningAction } from '#src/requests/warningAction.tsx';
import { alertWords, WARN } from '#src/requests/warnings.ts';
import { useAccountLabel } from '#src/usage/AccountName.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useRefs } from '#src/ui/refs.tsx';

// The alerts that ask something of the person; the others go to the bell's list only.
const ACTED = new Set(['disk', 'slow', 'login', 'github', 'delivery', 'signin']);

/** The newest alert still waiting, until it is acted on, dismissed or over. */
export function BarAlert() {
  const ids = newAlerts.useValue();
  // The events are this Mac's, and its requests come first.
  const own = useAllRequests()?.[0];
  const p = [...ids]
    .reverse()
    .map((id) => own?.data.alerts.find((a) => a.id === id))
    // A suspended account has nothing to press.
    .find((a) => a?.warning && ACTED.has(a.warning.kind) && !(a.warning.kind === 'signin' && a.warning.reason !== 'ended'));
  if (!own || !p) return null;
  return (
    <InCluster id={own.cluster}>
      <Line key={p.id} p={p} />
    </InCluster>
  );
}

function Line({ p }: { p: PendingRequest }) {
  const nameOf = useNameOf();
  const accountLabel = useAccountLabel();
  const nodes = useRead('node.status', {}).data?.nodes;
  const refs = useRefs();
  const dismiss = useWrite('warning.dismiss');
  const actionOf = useWarningAction();
  const lost = useLost();
  const warning = p.warning!;
  const action = actionOf(warning);
  if (!action) return null;
  const Icon = WARN[warning.kind];
  const words = alertWords(warning, { nameOf, accountLabel, deviceName: (id) => nodes?.find((n) => n.id === id)?.name }) || refs(p.title);
  const act = () => {
    putAway(p.id!);
    action.run();
  };
  const end = () => dismiss.mutate({ id: p.id! });
  return (
    <span role="status" className="flex min-w-36 shrink items-center gap-2 text-fg">
      <Icon size={14} className="shrink-0 text-warning-text" />
      <span className="truncate" title={typeof words === 'string' ? words : undefined}>
        {words}
      </span>
      <button type="button" className="shrink-0 font-medium text-accent hover:underline" onClick={act}>
        {action.label}
      </button>
      <IconButton size="sm" label="Dismiss" disabled={lost} onClick={end}>
        <X size={12} />
      </IconButton>
    </span>
  );
}
