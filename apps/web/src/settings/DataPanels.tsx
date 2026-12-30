// What a row of Settings > Data opens to: ruled lines under it, no card. The tasks and chats: each machine that keeps a copy. A workspace: the machine its code is on, and where GitHub stands.
import { Folder, TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import { useRead } from '@handline/app-data';
import { ago } from '@handline/app-core/shared';
import { KIND_ICON } from '#src/settings/DeviceControls.tsx';
import { Pill, NOTE } from '#src/settings/DataPill.tsx';
import { type Copy, type FolderRow, type Item } from '#src/settings/data/dataStatus.ts';
import { type DeviceRow } from '#src/settings/data/devices.ts';
import { MoveMenu, ShareToCopy } from '#src/settings/DataMoves.tsx';
import { openSettings } from '#src/settings/open.ts';

/** One ruled line under an open row: its icon and name, then what it says, then what can be pressed. */
function Line({ icon, name, children, end }: { icon: ReactNode; name: ReactNode; children?: ReactNode; end?: ReactNode }) {
  return (
    <div className="flex min-h-10 items-center gap-2 border-t border-border pr-4 pl-18 text-sm">
      <span className="flex size-3.5 shrink-0 items-center justify-center text-muted">{icon}</span>
      <span className="flex w-36 shrink-0 items-center gap-1.5 truncate text-fg">{name}</span>
      <span className="flex min-w-0 flex-1 items-center gap-1.5 text-muted">{children}</span>
      {end}
    </div>
  );
}

const problem = 'text-danger';

/** A copy's state in words, each with its own mark. */
function CopyState({ copy, lowData }: { copy: Copy; lowData: boolean }) {
  if (copy.main) return <>Live</>;
  const network = lowData ? 'Low Data Mode' : 'cellular data';
  const why = copy.why === 'cellular' ? network : (copy.why ?? 'away');
  if (copy.state === 'paused') return <>Paused · {why}</>;
  if (copy.state === 'stopped')
    return (
      <span className={`flex items-center gap-1.5 ${problem}`}>
        <TriangleAlert size={12} />
        Stopped{copy.since ? ` · ${ago(copy.since)} ago` : ''}
      </span>
    );
  return <>{copy.behind_s ? `${copy.behind_s}s behind` : 'Level'}</>;
}

export function ChatsPanel({
  item,
  rows,
  nameOf,
}: {
  item: Extract<Item, { kind: 'chats' }>;
  rows: DeviceRow[];
  nameOf: (node: string) => string;
}) {
  const iconOf = (node: string) => {
    const Icon = KIND_ICON[rows.find((r) => r.node?.id === node)?.kind ?? 'desktop'];
    return <Icon size={14} />;
  };
  return (
    <div>
      {item.holders.map((c) => (
        <Line key={c.node} icon={iconOf(c.node)} name={nameOf(c.node)} end={c.main && <MoveMenu chats={item.holders} />}>
          <CopyState copy={c} lowData={rows.find((r) => r.node?.id === c.node)?.node?.metered === 'low_data'} />
          {c.update_needed && (
            <>
              <span>·</span>
              <span className="flex items-center gap-1.5 text-warning-text">
                <TriangleAlert size={12} />
                Needs an update to take over
              </span>
            </>
          )}
        </Line>
      ))}
      <ShareToCopy />
    </div>
  );
}

/** A workspace's folders, one ruled line each: its copy count and what is wrong. */
export function FoldersPanel({ folders }: { folders: FolderRow[] }) {
  return (
    <div>
      {folders.map((f) => (
        <Line key={f.name} icon={<Folder size={14} />} name={f.name}>
          <Pill tone={f.tone} copies={f.copies} />
          {f.note && <span className={`truncate text-xs ${NOTE[f.tone]}`}>{f.note}</span>}
        </Line>
      ))}
    </div>
  );
}

/** On a device's page: it keeps a copy of the tasks and chats, and how far behind; opens the Data page. Nothing for a device that keeps none. */
export function CopyLink({ node }: { node: string | undefined }) {
  const copy = useRead('data.status', {}).data?.chats.find((c) => c.node === node && !c.main);
  if (!copy) return null;
  const word = copy.update_needed
    ? 'needs an update'
    : copy.state === 'behind'
      ? `${copy.behind_s ?? 0}s behind`
      : copy.state === 'paused'
        ? 'paused'
        : copy.state === 'stopped'
          ? 'stopped'
          : 'level';
  return (
    <>
      <span>·</span>
      <button
        type="button"
        onClick={() => openSettings({ section: 'data' })}
        className="text-accent outline-none hover:underline focus-visible:ring-2 focus-visible:ring-accent"
      >
        Copy · {word}
      </button>
    </>
  );
}
