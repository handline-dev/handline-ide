// A workspace's Move to: a window with the machines switched On and their state (agents, CPU, memory), the workspace's own first, each
// with a way to its settings; the only one that can take it is picked, and Move turns until the workspace has moved or the daemon says why not.
import { classify, sentence, useRead, useWrite } from '@handline/app-data';
import { ArrowRight, Check, Laptop, Settings, TriangleAlert } from 'lucide-react';
import { useEffect, useState } from 'react';
import { useDevices, type DeviceRow } from '#src/settings/data/devices.ts';
import { Bar } from '#src/settings/ClusterList.tsx';
import { KIND_ICON, KIND_WORD, StateWord } from '#src/settings/DeviceControls.tsx';
import { MachineMarks, pickable } from '#src/settings/MachineItem.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { MenuItem } from '#src/ui/Menu.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { answered } from '#src/ui/guard.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { openSettings } from '#src/settings/open.ts';
import { toast } from '#src/ui/toast.tsx';
import { LoginRows, useMoveLogins } from '#src/workspace/MoveLogins.tsx';

const COLS = 'flex items-center gap-3';

/** Opens workspace ws's Move window; null while another machine that runs agents is not switched On. */
function useOpenMove(ws: string): (() => void) | null {
  const w = useRead('workspaces.list', {}).data?.workspaces.find((x) => x.key === ws);
  const others = useDevices().rows.filter((r) => r.runner && r.node && r.on && r.node.id !== w?.machine);
  if (!w || !others.length) return null;
  return () => {
    const g = answered();
    void openModal<string>(
      (close) => <MoveWindow ws={ws} name={w.name} from={w.machine ?? null} hold={g.hold} close={close} />,
      g.options,
    ).then((to) => to && toast(`${w.name} moved to ${to}`));
  };
}

/** The menu's item: shown when another machine that runs agents is switched On. */
export function MoveTo({ ws }: { ws: string }) {
  const open = useOpenMove(ws);
  if (!open) return null;
  return (
    <MenuItem icon={<Laptop size={14} />} onClick={open}>
      Move to…
    </MenuItem>
  );
}

function MoveWindow({
  ws,
  name,
  from,
  hold,
  close,
}: {
  ws: string;
  name: string;
  /** The machine the project is on now. */
  from: string | null;
  /** Takes what a dismissal does here: false stays open. */
  hold: (answer: () => boolean) => void;
  close: Close<string>;
}) {
  const all = useDevices().rows.filter((r) => r.runner && r.node && (r.on || r.node.id === from));
  const free = pickable(all).filter((r) => !r.behind && r.node?.id !== from);
  const rows = [...all.filter((r) => r.node?.id === from), ...all.filter((r) => r.node?.id !== from)];
  const [picked, setPicked] = useState<string | null>(free.length === 1 ? (free[0]?.id ?? null) : null);
  const to = free.find((r) => r.id === picked) ?? null;
  const gone = all.find((r) => r.node?.id === from && r.state === 'offline');
  const move = useWrite('workspace.move');
  const call = useAction();
  const logins = useMoveLogins(ws, to?.node?.id);
  const { cancel } = logins;
  // While it logs in, a dismissal goes back to the list; while it moves, it does nothing.
  useEffect(() =>
    hold(() => {
      cancel?.();
      return !cancel && !call.busy;
    }),
  );
  const go = async () => {
    if (!to) return;
    let moved = false;
    await call.go(async () => {
      if (!(await logins.run())) return;
      await move.mutateAsync({ workspace: ws, machine: to.node?.id ?? to.id }).catch((e: unknown) => {
        throw new Error(sentence(classify(e)));
      });
      moved = true;
    });
    if (moved) close(to.name);
  };
  if (logins.steps) return logins.steps;
  return (
    <ModalFrame
      title={`Move the ${name} workspace`}
      size="xl"
      onClose={() => close()}
      footer={
        <>
          <Button disabled={call.busy} onClick={() => close()}>
            Cancel
          </Button>
          <Button variant="primary" icon={<ArrowRight />} disabled={!to} busy={call.busy || logins.reading} onClick={() => void go()}>
            {logins.asks ? 'Log in and move' : to ? `Move to ${to.name}` : 'Move'}
          </Button>
        </>
      }
    >
      <div role="radiogroup" aria-label="Device" className="flex flex-col">
        <div className="flex border-b border-border pb-2 text-xs text-muted">
          <div className={`${COLS} min-w-0 flex-1`}>
            <span className="w-4 shrink-0" />
            <span className="min-w-0 flex-1">Device</span>
            <span className="w-32 shrink-0">Agents</span>
            <span className="w-24 shrink-0">CPU</span>
            <span className="w-24 shrink-0">Memory</span>
          </div>
          <span className="w-7 shrink-0" />
        </div>
        {rows.map((r) => (
          <MachineRow
            key={r.id}
            r={r}
            here={r.node?.id === from}
            can={free.includes(r)}
            on={picked === r.id}
            disabled={call.busy}
            pick={() => setPicked(r.id)}
            settings={() => {
              close();
              openSettings({ section: 'devices', device: r.id });
            }}
          />
        ))}
      </div>
      {to && <LoginRows rows={logins.rows} device={to.name} disabled={call.busy} change={logins.change} />}
      {gone && to && (
        <p className="flex items-center gap-2 pt-3 text-sm text-warning-text">
          <TriangleAlert size={14} className="shrink-0" aria-hidden />
          Unpushed work stays on {gone.name}
        </p>
      )}
    </ModalFrame>
  );
}

function MachineRow({
  r,
  here,
  can,
  on,
  disabled,
  pick,
  settings,
}: {
  r: DeviceRow;
  /** The workspace is on it now. */
  here: boolean;
  /** On, online and on the master's version: it can take the project. */
  can: boolean;
  on: boolean;
  disabled: boolean;
  pick: () => void;
  /** Opens its page in Settings > Devices. */
  settings: () => void;
}) {
  const Icon = KIND_ICON[r.kind ?? 'mac'];
  const n = r.node;
  const live = r.state === 'on';
  const dim = can || here ? '' : 'opacity-50';
  const dash = <span className="text-muted">—</span>;
  return (
    <div className={`flex items-center border-b border-border ${on ? 'bg-selected' : ''}`}>
      <button
        type="button"
        role="radio"
        aria-checked={on}
        disabled={disabled || !can}
        onClick={pick}
        data-machine={r.id}
        className={`${COLS} min-h-14 min-w-0 flex-1 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset ${can && !disabled && !on ? 'hover:bg-hover/30' : ''}`}
      >
        <span
          aria-hidden
          className={`ml-1 flex size-4 shrink-0 items-center justify-center rounded-full border ${on ? 'border-accent bg-accent text-accent-fg' : 'border-border'} ${can ? '' : 'opacity-50'}`}
        >
          {on && <Check size={12} />}
        </span>
        <span className={`flex min-w-0 flex-1 flex-col gap-0.5 ${dim}`}>
          <span className="flex min-w-0 items-center gap-2">
            <Icon size={16} role="img" aria-label={KIND_WORD[r.kind ?? 'mac']} className="shrink-0 text-muted" />
            <span className="truncate font-medium text-fg">{r.name}</span>
            <MachineMarks r={r} />
            {here && <span className="shrink-0 whitespace-nowrap text-xs text-muted">Current</span>}
          </span>
          <span className="flex items-center gap-2 pl-6 text-xs text-muted">
            <StateWord row={r} />
            {r.behind && !here && (
              <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-warning-text">
                <TriangleAlert size={12} aria-hidden /> Other version
              </span>
            )}
          </span>
        </span>
        <span className={`w-32 shrink-0 whitespace-nowrap tabular-nums text-fg ${dim}`}>
          {live && n?.agents ? `${n.agents.working} working / ${n.agents.total}` : dash}
        </span>
        <span className={`w-24 shrink-0 ${dim}`}>{live && n?.cpu_pct != null ? <Bar pct={n.cpu_pct} label="CPU" /> : dash}</span>
        <span className={`w-24 shrink-0 ${dim}`}>{live && n?.mem_pct != null ? <Bar pct={n.mem_pct} label="Memory" /> : dash}</span>
      </button>
      <IconButton label={`${r.name} settings`} disabled={disabled} onClick={settings}>
        <Settings size={16} />
      </IconButton>
    </div>
  );
}
