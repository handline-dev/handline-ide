// What stops agents on a device, on its page: one row a reason, with the agents it stops and the button that clears it.
import { passesByItself } from '@handline/app-core/devices';
import { useNameOf, useOwnerOf } from '@handline/app-data';
import { ChevronRight, Clock, Download, RefreshCw, TriangleAlert } from 'lucide-react';
import { useCluster } from '#src/connection/clusters.tsx';
import { canInstall, InstallButton, useInstall } from '#src/install/install.tsx';
import { openInstall } from '#src/install/InstallModal.tsx';
import { ToolUpdate } from '#src/settings/ToolUpdate.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { useDeviceUpdating } from '#src/settings/DeviceUpdate.tsx';
import { refused } from '#src/settings/DeviceControls.tsx';
import { openSettings } from '#src/settings/open.ts';
import { Button } from '#src/ui/Button.tsx';
import { Appearing, GrowList } from '#src/ui/Grow.tsx';
import { canUpdate, type DeviceRow, type useDevices } from '#src/settings/data/devices.ts';

type Devices = ReturnType<typeof useDevices>;
type Blocker = DeviceRow['blockers'][number];

/** The agents a row names before the rest are a count. */
const NAMED = 3;

export function Blockers({ row, q }: { row: DeviceRow; q: Devices }) {
  // A missing login is asked for once an agent waits for it (LoginNeeds).
  // The CPU limit is said in the Load card, under the number that causes it.
  const blockers = row.blockers.filter((b) => b.kind !== 'load' && b.kind !== 'login');
  return (
    <Appearing gap={6}>
      {blockers.length > 0 && (
        <div className="@container flex flex-col divide-y divide-border rounded-xl border border-border bg-bg">
          <GrowList>
            {blockers.map((b) => {
              if (b.kind === 'cli_old')
                return (
                  <ToolUpdate
                    key={`${b.kind}:${b.text}:${b.detail ?? ''}:${b.account ?? ''}:${b.cause ?? ''}:${b.workspace ?? ''}`}
                    row={row}
                    blocker={b}
                    stopped={
                      stopsAll(b, row) ? <span className="shrink-0 font-medium">All agents</span> : <Stopped agents={b.agents ?? []} />
                    }
                  />
                );
              const tool = toolToInstall(b, row);
              if (tool) return <InstallRow key={`${b.kind}:${b.vendor}`} blocker={b} row={row} tool={tool} />;
              const Icon = passesByItself(b) ? Clock : TriangleAlert;
              return (
                <div
                  key={`${b.kind}:${b.text}:${b.detail ?? ''}:${b.account ?? ''}:${b.cause ?? ''}:${b.workspace ?? ''}`}
                  data-blocker={b.kind}
                  className="flex flex-col px-4 py-1.5 text-sm"
                >
                  <div className="flex min-h-7 items-center gap-3">
                    <Icon size={14} className={`shrink-0 ${passesByItself(b) ? 'text-muted' : 'text-warning-text'}`} />
                    <div className="flex min-w-0 flex-1 flex-col gap-x-4 @lg:flex-row @lg:items-center">
                      <span className="flex min-w-0 flex-1 flex-col">
                        <span>{b.text}</span>
                        {b.detail && <span className="text-xs text-muted">{b.detail}</span>}
                      </span>
                      {stopsAll(b, row) ? <span className="shrink-0 font-medium">All agents</span> : <Stopped agents={b.agents ?? []} />}
                    </div>
                    <Fix b={b} row={row} q={q} />
                  </div>
                </div>
              );
            })}
          </GrowList>
        </div>
      )}
    </Appearing>
  );
}

function InstallRow({ blocker, row, tool }: { blocker: Blocker; row: DeviceRow; tool: string }) {
  const install = useInstall(tool);
  return (
    <div className="flex min-h-12 items-center gap-3 px-4 py-1.5 text-sm">
      {install.running ? <Spinner size={14} /> : <TriangleAlert size={14} className="shrink-0 text-warning-text" />}
      <span className="flex min-w-0 flex-1 flex-col gap-x-4 @lg:flex-row @lg:items-center">
        <span className="flex min-w-0 flex-1 flex-col">
          <span>{blocker.text}</span>
          {(install.running || install.failed || blocker.detail) && (
            <span className="text-xs text-muted">
              {install.running ? (
                'Installing…'
              ) : install.failed ? (
                <>
                  Install failed ·{' '}
                  <button type="button" className="text-accent hover:underline" onClick={() => openInstall(tool)}>
                    Details
                  </button>
                </>
              ) : (
                blocker.detail
              )}
            </span>
          )}
        </span>
        {stopsAll(blocker, row) ? <span className="shrink-0 font-medium">All agents</span> : <Stopped agents={blocker.agents ?? []} />}
      </span>
      <InstallButton tool={tool} icon={<Download />}>
        Install
      </InstallButton>
    </div>
  );
}

/** Whether clearing it frees every agent: `all` is also on a reason of some agents when other reasons stop the rest. */
const stopsAll = (b: Blocker, row: DeviceRow): boolean => !!b.all && !row.blockers.some((o) => o !== b && o.agents?.length);

/** The missing CLI an Install here puts in: tools.install runs on the master only, so only for the person at it. */
function toolToInstall(b: Blocker, row: DeviceRow): string | null {
  const atMaster = row.master && row.here;
  if (b.kind !== 'cli' || !atMaster) return null;
  return b.vendor && canInstall(b.vendor) ? b.vendor : null;
}

/** What clears a reason from here; nothing for one that is cleared on the machine itself or passes by itself. */
function Fix({ b, row, q }: { b: Blocker; row: DeviceRow; q: Devices }) {
  const cluster = useCluster();
  const updating = useDeviceUpdating(row).on;
  switch (b.kind) {
    case 'account':
      return <AccountLink b={b} cluster={cluster} />;
    case 'version':
      return (
        !updating &&
        canUpdate(row) && (
          <Button icon={<RefreshCw />} disabled={q.pending !== null} onClick={() => void q.update(row).catch(refused)}>
            Update
          </Button>
        )
      );
    default:
      return null;
  }
}

/** Where an account row's cause is cleared: the account itself, or the workspace whose rule leaves it out; none for another person's
 * account (their own is what is missing) or a cause the daemon does not say. */
function AccountLink({ b, cluster }: { b: Blocker; cluster: string }) {
  const to =
    b.cause === 'rule' && b.workspace
      ? { label: 'Workspace', go: { section: 'workspace' as const, workspace: b.workspace, cluster } }
      : b.cause === 'paused' || b.cause === 'pinned_paused' || b.cause === 'no_credits'
        ? { label: 'AI accounts', go: { section: 'accounts' as const, account: b.account, cluster } }
        : null;
  if (!to) return null;
  return (
    <button
      type="button"
      onClick={() => openSettings(to.go)}
      className="flex shrink-0 items-center gap-1 rounded-sm text-accent outline-none hover:underline focus-visible:ring-2 focus-visible:ring-accent"
    >
      {to.label}
      <ChevronRight size={14} />
    </button>
  );
}

function Stopped({ agents }: { agents: string[] }) {
  const nameOf = useNameOf();
  const ownerOf = useOwnerOf();
  if (agents.length === 0) return null;
  const names = [...new Set(agents.map((a) => nameOf(ownerOf(a))))];
  const rest = names.slice(NAMED);
  return (
    <span className="flex min-w-0 items-center gap-2 text-muted">
      <span className="truncate">{names.slice(0, NAMED).join(', ')}</span>
      {rest.length > 0 && (
        <span title={rest.join(', ')} className="shrink-0 rounded-full bg-surface px-2 text-xs leading-5 tabular-nums">
          +{rest.length}
        </span>
      )}
    </span>
  );
}
