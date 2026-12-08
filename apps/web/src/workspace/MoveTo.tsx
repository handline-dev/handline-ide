// A workspace's Move to: a window with the machines switched On and their state (agents, CPU, memory), the workspace's own first, each
// with a way to its settings; one online is picked, and Move turns until the workspace has moved or the daemon says why not.
import { classify, sentence, useRead, useWrite } from '@handline/app-data';
import { ArrowRight, Check, Laptop, Settings, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { useDevices, type DeviceRow } from '#src/settings/data/devices.ts';
import { Bar } from '#src/settings/ClusterList.tsx';
import { KIND_ICON, KIND_WORD, StateWord } from '#src/settings/DeviceControls.tsx';
import { MachineMarks, pickable } from '#src/settings/MachineItem.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { MenuItem } from '#src/ui/Menu.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { guarded } from '#src/ui/guard.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { openSettings } from '#src/settings/open.ts';
import { toast } from '#src/ui/toast.tsx';

const COLS = 'flex items-center gap-3';

/** Opens workspace ws's Move window; null while another machine that runs agents is not switched On. */
export function useOpenMove(ws: string): (() => void) | null {
  const w = useRead('workspaces.list', {}).data?.workspaces.find((x) => x.key === ws);
  const others = useDevices().rows.filter((r) => r.runner && r.node && r.on && r.node.id !== w?.machine);
  if (!w || !others.length) return null;
  return () => {
    const g = guarded((run: () => Promise<unknown>) => run());
    void openModal<string>(
      (close) => <MoveWindow ws={ws} name={w.name} from={w.machine ?? null} run={g.run!} close={close} />,
      g.options,
    ).then((to) => to && toast(`The ${w.name} workspace moved to ${to}.`));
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
  run,
  close,
}: {
  ws: string;
  name: string;
  /** The machine the project is on now. */
  from: string | null;
  run: (call: () => Promise<unknown>) => Promise<unknown>;
  close: Close<string>;
}) {
  const all = useDevices().rows.filter((r) => r.runner && r.node && (r.on || r.node.id === from));
  const free = pickable(all).filter((r) => r.node?.id !== from);
  const rows = [...all.filter((r) => r.node?.id === from), ...all.filter((r) => r.node?.id !== from)];
  const [picked, setPicked] = useState<string | null>(free.length === 1 ? (free[0]?.id ?? null) : null);
  const to = free.find((r) => r.id === picked) ?? null;
  const gone = all.find((r) => r.node?.id === from && r.state === 'offline');
  const move = useWrite('workspace.move');
  const call = useAction();
  const go = () =>
    to &&
    void call
      .go(() =>
        run(() =>
          move.mutateAsync({ workspace: ws, machine: to.node?.id ?? to.id }).catch((e: unknown) => {
            throw new Error(sentence(classify(e)));
          }),
        ),
      )
      .then((ok) => ok && close(to.name));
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
          <Button variant="primary" icon={<ArrowRight />} disabled={!to} busy={call.busy} onClick={go}>
            {to ? `Move to ${to.name}` : 'Move'}
          </Button>
        </>
      }
    >
      <div role="radiogroup" aria-label="Device" className="flex flex-col">
        <div className="flex border-b border-border pb-2 text-xs text-muted">
          <div className={`${COLS} min-w-0 flex-1`}>
            <span className="min-w-0 flex-1 pl-1">Device</span>
            <span className="w-32 shrink-0">Agents</span>
            <span className="w-24 shrink-0">CPU</span>
            <span className="w-24 shrink-0">Memory</span>
            <span className="w-12 shrink-0" />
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
      {gone && to && (
        <ul className="flex flex-col gap-1 pt-3 text-sm text-warning">
          <li className="flex items-center gap-2">
            <TriangleAlert size={14} className="shrink-0" aria-hidden />
            {gone.name} offline · {to.name} clones its remote
          </li>
          <li className="pl-5.5">Unpushed work stays on {gone.name}</li>
        </ul>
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
  /** On and online: it can take the project. */
  can: boolean;
  on: boolean;
  disabled: boolean;
  pick: () => void;
  /** Opens its page in Settings > Devices. */
  settings: () => void;
}) {
  const Icon = KIND_ICON[r.kind ?? 'mac'];
  const l = r.load;
  const live = r.state === 'on' && (l?.online ?? false);
  const dash = <span className="text-muted">—</span>;
  return (
    <div className="flex items-center border-b border-border">
      <button
        type="button"
        role="radio"
        aria-checked={on}
        disabled={disabled || !can}
        onClick={pick}
        data-machine={r.id}
        className={`${COLS} min-h-14 min-w-0 flex-1 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset ${on ? 'bg-selected' : can && !disabled ? 'hover:bg-hover/30' : ''}`}
      >
        <span className={`flex min-w-0 flex-1 flex-col gap-0.5 pl-1 ${can || here ? '' : 'opacity-50'}`}>
          <span className="flex min-w-0 items-center gap-2">
            <Icon size={16} role="img" aria-label={KIND_WORD[r.kind ?? 'mac']} className="shrink-0 text-muted" />
            <span className="truncate font-medium text-fg">{r.name}</span>
            <MachineMarks r={r} />
          </span>
          <span className="pl-6 text-xs text-muted">
            <span className="flex items-center gap-1">
              <StateWord row={r} />
              {here && <span>· The workspace is here</span>}
            </span>
          </span>
        </span>
        <span className={`w-32 shrink-0 whitespace-nowrap tabular-nums text-fg ${can || here ? '' : 'opacity-50'}`}>
          {live && l?.agents ? `${l.agents.working} working / ${l.agents.total}` : dash}
        </span>
        <span className="w-24 shrink-0">{live && l?.cpu != null ? <Bar pct={l.cpu} label="CPU" /> : dash}</span>
        <span className="w-24 shrink-0">{live && l?.mem != null ? <Bar pct={l.mem} label="Memory" /> : dash}</span>
        <span className="flex w-12 shrink-0 justify-end pr-1">
          <Check size={16} className={`text-accent ${on ? '' : 'invisible'}`} aria-hidden />
        </span>
      </button>
      <IconButton label={`${r.name} settings`} disabled={disabled} onClick={settings}>
        <Settings size={16} />
      </IconButton>
    </div>
  );
}
