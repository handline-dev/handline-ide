import { useNow } from '@handline/app-react';
import { agoOrDate, bytesText } from '@handline/app-core/shared';
import { AppWindow, CircleStop, ExternalLink, Server, Smartphone } from 'lucide-react';
import { useCluster } from '#src/connection/clusters.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { shell } from '#src/shell.ts';
import { openRecordedServer } from '#src/tools/recordedServer.ts';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Mark } from '#src/ui/Face.tsx';
import { GROUPS, groupOf, type RunningData, type Thing } from '#src/usage/runningData.tsx';

const ICON = { server: Server, simulator: Smartphone, app: AppWindow };
const WORD = { server: 'Server', simulator: 'Simulator', app: 'App' };

export function RunningRow({
  thing,
  data,
  selecting,
  checked,
  toggle,
  compact = false,
  onOpened,
}: {
  thing: Thing;
  data: RunningData;
  selecting?: boolean;
  checked?: boolean;
  toggle?: () => void;
  compact?: boolean;
  onOpened?: () => void;
}) {
  const now = useNow();
  const cluster = useCluster();
  // eslint-disable-next-line no-restricted-syntax -- a server's tab carries the recorded listener, which no link can
  const openTab = useOpenTab();
  const listener = thing.listeners?.find((entry) => entry.port === thing.ports[0]) ?? thing.listeners?.[0];
  const openable = thing.kind === 'server' && !!listener && !!shell()?.webPaint && !!shell()?.webRoute;
  const Icon = ICON[thing.kind];
  const device = data.nodes.find((node) => node.id === thing.node)?.name ?? thing.node;
  const task = data.tasks.find((item) => item.id === thing.task);
  const minutes = thing.stops_at ? Math.floor((Date.parse(thing.stops_at) - now) / 60_000) : 0;
  const reason = thing.state === 'asked' ? thing.reason : thing.state === 'web_tab' ? 'Open in a web tab' : null;
  const detail =
    reason ??
    (thing.task != null ? (
      <>
        <span className="text-accent">T{thing.task}</span>
        {task ? ` ${task.title}` : ''}
      </>
    ) : (
      thing.folder
    ));
  const stop = (anchor: HTMLElement) => void data.askStop(anchor, [thing]);
  const open = () => {
    if (listener && openRecordedServer(openTab, cluster, { node: thing.node, id: thing.id, ...listener })) onOpened?.();
  };
  if (compact)
    return (
      <div className="group flex items-center gap-2 rounded-md px-2 py-1.5 hover:bg-hover/30">
        <Icon size={14} className={`shrink-0 ${GROUPS[groupOf(thing)].tone}`} />
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="flex min-w-0 items-baseline gap-2">
            <span className="truncate text-sm text-fg">{thing.name}</span>
            <span className="shrink-0 text-xs text-muted">{WORD[thing.kind]}</span>
          </span>
          <span className="truncate text-xs text-muted">
            {[thing.agent && data.nameOf(thing.agent), device, agoOrDate(thing.since, now)].filter(Boolean).join(' · ')}
          </span>
        </span>
        <span className="text-xs text-muted tabular-nums">{bytesText(thing.memory_bytes)}</span>
        {openable ? (
          <IconButton label="Open" onClick={open}>
            <ExternalLink size={14} />
          </IconButton>
        ) : (
          <span className="w-6" />
        )}
        <IconButton label="Stop" disabled={data.busy.has(thing.id)} onClick={(event) => stop(event.currentTarget)}>
          <CircleStop size={14} />
        </IconButton>
      </div>
    );
  return (
    <div className="group relative flex h-13 items-center gap-3 border-b border-border px-2 text-sm last:border-b-0 hover:bg-hover/30">
      {selecting && (
        <input
          aria-label={`Select ${thing.name}`}
          type="checkbox"
          checked={checked && !data.busy.has(thing.id)}
          disabled={data.busy.has(thing.id)}
          onChange={toggle}
          className="size-4 shrink-0 accent-accent"
        />
      )}
      <Icon size={16} className={`shrink-0 ${GROUPS[groupOf(thing)].tone}`} aria-label={WORD[thing.kind]} />
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="flex min-w-0 items-baseline gap-2">
          <span className="truncate text-fg">{thing.name}</span>
          <span className="shrink-0 text-xs text-muted">{WORD[thing.kind]}</span>
          {minutes > 0 && thing.state === 'left_over' && <span className="shrink-0 text-xs text-warning-text">Stops in {minutes}m</span>}
        </span>
        <span className={`truncate text-xs text-muted ${detail ? '' : 'hidden @[0rem]:block @[40rem]:hidden'}`}>
          <span className="@[40rem]:hidden">
            {device}
            {detail ? ' · ' : ''}
          </span>
          {detail}
        </span>
      </span>
      <span className="flex w-7 shrink-0 items-center gap-1.5 @[40rem]:w-30">
        {thing.agent && (
          <>
            <Mark who={thing.agent} size={16} />
            <span className="hidden truncate @[40rem]:inline">{data.nameOf(thing.agent)}</span>
          </>
        )}
      </span>
      <span className="hidden w-26 shrink-0 truncate text-muted @[40rem]:inline">{device}</span>
      <span className="flex w-26 shrink-0 justify-end gap-3 tabular-nums group-focus-within:invisible group-hover:invisible">
        <span className="w-9 text-right text-muted">{agoOrDate(thing.since, now)}</span>
        <span className="w-14 text-right">{bytesText(thing.memory_bytes)}</span>
      </span>
      <span className="pointer-events-none absolute right-2 flex items-center gap-1 opacity-0 group-focus-within:pointer-events-auto group-focus-within:opacity-100 group-hover:pointer-events-auto group-hover:opacity-100">
        {openable && (
          <IconButton label="Open" onClick={open}>
            <ExternalLink size={14} />
          </IconButton>
        )}
        <Button size="sm" icon={<CircleStop />} busy={data.busy.has(thing.id)} onClick={(event) => stop(event.currentTarget)}>
          Stop
        </Button>
      </span>
    </div>
  );
}
