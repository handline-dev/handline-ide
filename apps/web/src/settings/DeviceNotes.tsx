// What stops agents on a device, on its page: one row a reason, with the agents it stops and the button that clears it.
import { passesByItself } from '@handline/app-core/devices';
import { useNameOf } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { ChevronDown, ChevronRight, Clock, Download, RefreshCw, TriangleAlert } from 'lucide-react';
import { useCluster } from '#src/connection/clusters.tsx';
import { canInstall, InstallButton, Installing } from '#src/install/install.tsx';
import { DeviceUpdate } from '#src/settings/DeviceUpdate.tsx';
import { CpuMenu } from '#src/settings/CpuMenu.tsx';
import { refused } from '#src/settings/DeviceControls.tsx';
import { openSettings } from '#src/settings/open.ts';
import { Button } from '#src/ui/Button.tsx';
import { ConnectGithubButton } from '#src/usage/GithubAccount.tsx';
import { canUpdate, type DeviceRow, type useDevices } from '#src/settings/data/devices.ts';

type Devices = ReturnType<typeof useDevices>;
type Blocker = DeviceRow['blockers'][number];

/** The agents a row names before the rest are a count. */
const NAMED = 3;

export function Blockers({ row, q }: { row: DeviceRow; q: Devices }) {
  // A missing login is asked for once an agent waits for it (LoginNeeds); here only while it is why the device cannot be turned on.
  const blockers = row.blockers.filter((b) => b.kind !== 'login' || (b.all && !row.on));
  if (blockers.length === 0) return null;
  return (
    <div className="@container flex flex-col border-t border-border">
      {blockers.map((b) => {
        const Icon = passesByItself(b) ? Clock : TriangleAlert;
        const tool = toolToInstall(b, row);
        return (
          <div
            key={`${b.kind}:${b.text}:${b.detail ?? ''}:${b.account ?? ''}:${b.cause ?? ''}:${b.workspace ?? ''}`}
            data-blocker={b.kind}
            className="flex flex-col border-b border-border py-1.5 text-sm"
          >
            <div className="flex min-h-7 items-center gap-3">
              <Icon size={14} className={`shrink-0 ${passesByItself(b) ? 'text-muted' : 'text-warning'}`} />
              <div className="flex min-w-0 flex-1 flex-col gap-x-4 @lg:flex-row @lg:items-center">
                <span className="flex min-w-0 flex-1 flex-col">
                  <span>{b.text}</span>
                  {b.detail && <span className="text-xs text-muted">{b.detail}</span>}
                </span>
                {stopsAll(b, row) ? <span className="shrink-0 font-medium">All agents</span> : <Stopped agents={b.agents ?? []} />}
              </div>
              <Fix b={b} row={row} q={q} />
            </div>
            {tool && (
              <div className="pl-6.5">
                <Installing tool={tool} />
              </div>
            )}
          </div>
        );
      })}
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
  const me = useMe();
  const tool = toolToInstall(b, row);
  const cluster = useCluster();
  switch (b.kind) {
    case 'account':
      return <AccountLink b={b} cluster={cluster} />;
    case 'version':
      return (
        <DeviceUpdate row={row} offer={canUpdate(row)}>
          {canUpdate(row) && (
            <Button icon={<RefreshCw />} disabled={q.pending !== null} onClick={() => void q.update(row).catch(refused)}>
              Update
            </Button>
          )}
        </DeviceUpdate>
      );
    case 'cli':
      return (
        tool && (
          <InstallButton tool={tool} icon={<Download />}>
            Install
          </InstallButton>
        )
      );
    case 'load':
      return (
        row.mine && (
          <CpuMenu
            row={row}
            q={q}
            trigger={
              <Button busy={q.pending === `cpu_limit_pct:${row.id}`}>
                {row.node?.cpu_limit_pct ? `Limit ${row.node.cpu_limit_pct}%` : 'No limit'}
                <ChevronDown size={14} />
              </Button>
            }
          />
        )
      );
    case 'push':
      return row.mine && row.node && b.connect_github === me && <ConnectGithubButton machine={row.node.id} />;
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
  if (agents.length === 0) return null;
  const names = agents.map((a) => nameOf(a));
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
