import { BellRing } from 'lucide-react';
import { Spinner } from '#src/ui/Loading.tsx';
import { RunningSection, useRunningActions } from '#src/requests/RunningActions.tsx';
import { InCluster } from '#src/connection/clusters.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { useState, type RefObject } from 'react';
import { AnimatePresence, motion } from 'framer-motion';
import { dismissInstall, dismissNoCopy } from '#src/requests/dismissed.ts';
import { InstallAlertRow, useInstallAlerts } from '#src/requests/InstallAlertRow.tsx';
import { MacAlertRow } from '#src/requests/MacAlertRow.tsx';
import { NoCopyRow, useNoCopy } from '#src/requests/NoCopyRow.tsx';
import { TurnLine } from '#src/requests/rows.tsx';
import { ServiceRow, useDownService } from '#src/requests/ServiceRow.tsx';
import { useAllRequests } from '#src/requests/shared.tsx';
import { ClearAlerts, clearable } from '#src/requests/ClearAlerts.tsx';
import { Appearing, GrowList } from '#src/ui/Grow.tsx';

/** The bar's bell, drawn only while something about the machine is wrong (a stopped service, a full disk, a login, a stall): its number,
 * red with the service down; a click lists them, each answered in its row. Questions to the founder are Requests, in the sidebar. */
export function AlertsButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const [shown, setShown] = useState(false);
  const all = useAllRequests() ?? [];
  const stopped = useDownService();
  const down = !!stopped;
  const rows = all.flatMap((a) => a.data.alerts.map((p) => ({ cluster: a.cluster, p, key: `${a.cluster}/${p.source}:${p.id ?? p.task}` })));
  const byCluster = new Map(all.map((a) => [a.cluster, a.data.alerts.flatMap((p) => clearable(p) ?? [])]));
  const failedInstalls = useInstallAlerts();
  const noCopy = useNoCopy();
  const own = [...failedInstalls.map((i) => () => dismissInstall(i.tool)), ...(noCopy ? [dismissNoCopy] : [])];
  const count = rows.length + failedInstalls.length + (down ? 1 : 0) + (noCopy ? 1 : 0);
  const running = useRunningActions();
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={shown}
      onOpenChange={setShown}
      trigger={
        <button
          type="button"
          className={`flex w-8 shrink-0 items-center gap-1 ${count ? 'text-fg' : 'text-muted'}`}
          aria-label={`Alerts, ${count}`}
        >
          {running.length ? (
            <Spinner size={14} className="text-accent" label="Running" />
          ) : (
            <BellRing size={14} className={down ? 'text-danger' : count ? 'text-warning-text' : ''} />
          )}
          {(count > 0 || !running.length) && <span className="tabular-nums">{count}</span>}
        </button>
      }
    >
      <div className="flex w-96 flex-col text-sm">
        <RunningSection rows={running} onOpened={() => setShown(false)} />
        <div className="flex items-center justify-between pr-1 pl-2">
          <p className="py-1 text-xs font-medium text-muted">Alerts</p>
          <ClearAlerts byCluster={byCluster} own={own} />
        </div>
        {count === 0 && <p className="px-2 py-1.5 text-muted">No alerts</p>}
        <Appearing>{stopped && <ServiceRow service={stopped} rowsBelow={count > 1} />}</Appearing>
        <Appearing>{noCopy && <NoCopyRow onOpened={() => setShown(false)} />}</Appearing>
        <GrowList>
          {failedInstalls.map((i) => (
            <InstallAlertRow key={i.tool} tool={i.tool} onOpened={() => setShown(false)} />
          ))}
        </GrowList>
        <AnimatePresence initial={false}>
          {rows.map(({ cluster, p, key }) => (
            <motion.div
              key={key}
              className="overflow-hidden"
              exit={{ opacity: 0, height: 0 }}
              transition={{ duration: 0.18, ease: 'easeOut' }}
            >
              <InCluster id={cluster}>
                {p.macos ? (
                  <MacAlertRow m={p.macos} onOpened={() => setShown(false)} />
                ) : (
                  <TurnLine peek p={p} onOpened={() => setShown(false)} />
                )}
              </InCluster>
            </motion.div>
          ))}
        </AnimatePresence>
      </div>
    </Popover>
  );
}
