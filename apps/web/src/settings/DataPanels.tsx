// What a row of Settings > Data opens to: ruled lines under it, no card. The tasks and chats: each machine that keeps a copy, with the
// switch that stops it, and a menu to keep one more. A workspace: the machine its code is on, and where GitHub stands.
import { Crown, Folder, Plus, TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import { useRead } from '@handline/app-data';
import { ago } from '@handline/app-core/shared';
import { KIND_ICON } from '#src/settings/DeviceControls.tsx';
import { Pill, NOTE } from '#src/settings/DataPill.tsx';
import { type Copy, type FolderRow, type Item } from '#src/settings/data/dataStatus.ts';
import { type DeviceRow } from '#src/settings/data/devices.ts';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';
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
function CopyState({ copy }: { copy: Copy }) {
  if (copy.main) return <>Main · live</>;
  if (copy.state === 'paused') return <>Paused · {copy.why ?? 'away'}</>;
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
  keep,
}: {
  item: Extract<Item, { kind: 'chats' }>;
  rows: DeviceRow[];
  nameOf: (node: string) => string;
  keep: (copy: { node: string; on: boolean }) => void;
}) {
  const holding = new Set(item.holders.map((c) => c.node));
  const others = rows.filter((r) => !r.master && !(r.node && holding.has(r.node.id)));
  const iconOf = (node: string) => {
    const Icon = KIND_ICON[rows.find((r) => r.node?.id === node)?.kind ?? 'desktop'];
    return <Icon size={14} />;
  };
  return (
    <div>
      {item.holders.map((c) => (
        <Line
          key={c.node}
          icon={iconOf(c.node)}
          name={
            <>
              {nameOf(c.node)}
              {c.main && <Crown size={12} aria-label="Main" className="shrink-0 text-muted" />}
            </>
          }
          end={c.main ? undefined : <Toggle on label={`Keep a copy on ${nameOf(c.node)}`} onChange={(on) => keep({ node: c.node, on })} />}
        >
          <CopyState copy={c} />
        </Line>
      ))}
      {others.length > 0 && (
        <div className="flex min-h-10 items-center border-t border-border pr-4 pl-18 text-sm">
          <Menu
            trigger={
              <button
                type="button"
                className="flex items-center gap-2 text-muted outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
              >
                <Plus size={14} />
                Keep a copy on…
              </button>
            }
          >
            {others.map((r) => (
              <MenuItem
                key={r.id}
                disabled={!r.runner || !r.online || !r.node}
                onClick={() => r.node && keep({ node: r.node.id, on: true })}
              >
                {r.name}
              </MenuItem>
            ))}
          </Menu>
        </div>
      )}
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
  const word =
    copy.state === 'behind'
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
