import { BellRing } from 'lucide-react';
import { InCluster } from '#src/connection/clusters.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { useEffect, useState, type RefObject } from 'react';
import { AnimatePresence, motion } from 'framer-motion';
import { GoneAlerts, goneKey, useGoneState } from '#src/requests/gone.tsx';
import { TurnLine } from '#src/requests/rows.tsx';
import { ServiceRow, useServiceDown } from '#src/requests/ServiceRow.tsx';
import { useAllRequests } from '#src/requests/shared.tsx';
import { ClearAlerts, clearable } from '#src/requests/ClearAlerts.tsx';

/** The bar's bell, drawn only while something about the machine is wrong (a stopped service, a full disk, a login, a stall): its number,
 * red with the service down; a click lists them, each answered in its row. Questions to the founder are Requests, in the sidebar. */
export function AlertsButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const [shown, setShown] = useState(false);
  const all = useAllRequests() ?? [];
  const down = useServiceDown();
  const goneState = useGoneState();
  const { gone, show } = goneState;
  const every = all.flatMap((a) =>
    a.data.alerts.map((p) => ({ cluster: a.cluster, p, key: `${a.cluster}/${p.source}:${p.id ?? p.task}` })),
  );
  const shownOf = (cluster: string, id: string | null) => !id || !gone.has(goneKey(cluster, id));
  const rows = every.filter(({ cluster, p }) => shownOf(cluster, clearable(p)));
  const byCluster = new Map(
    all.map((a) => [a.cluster, a.data.alerts.flatMap((p) => clearable(p) ?? []).filter((id) => shownOf(a.cluster, id))]),
  );
  // A dismissed alert the daemon has dropped is forgotten here, so one raised again later shows.
  const live = every.flatMap(({ cluster, p }) => {
    const id = clearable(p);
    return id ? [goneKey(cluster, id)] : [];
  });
  const stale = [...gone].filter((k) => !live.includes(k));
  useEffect(() => {
    if (stale.length > 0) show(stale);
  }, [stale.join('\n'), show]); // eslint-disable-line react-hooks/exhaustive-deps
  const count = rows.length + (down ? 1 : 0);
  // Kept open while its last rows fade out.
  if (count === 0 && !shown) return null;
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={shown}
      onOpenChange={setShown}
      trigger={
        <button type="button" className="flex items-center gap-1 text-fg" aria-label={`Alerts, ${count}`}>
          <BellRing size={14} className={down ? 'text-danger' : 'text-warning'} />
          <span className="tabular-nums">{count}</span>
        </button>
      }
    >
      <GoneAlerts value={goneState}>
        <div className="flex w-80 flex-col text-sm">
          <div className="flex items-center justify-between pr-1 pl-2">
            <p className="py-1 text-xs font-medium text-muted">Alerts</p>
            <ClearAlerts byCluster={byCluster} />
          </div>
          {down && <ServiceRow />}
          <AnimatePresence initial={false}>
            {rows.map(({ cluster, p, key }) => (
              <motion.div
                key={key}
                className="overflow-hidden"
                exit={{ opacity: 0, height: 0 }}
                transition={{ duration: 0.18, ease: 'easeOut' }}
              >
                <InCluster id={cluster}>
                  <TurnLine peek p={p} onOpened={() => setShown(false)} />
                </InCluster>
              </motion.div>
            ))}
          </AnimatePresence>
        </div>
      </GoneAlerts>
    </Popover>
  );
}
