// A workspace's Move to: one window through the whole move. It lists the machines that can take the workspace and starts the move on the
// one picked, shows each stage as the daemon reports it, then where the agents are, or why the move stopped. Closed, the move goes on:
// the workspace's row and the status bar show it and open the window again.
import { classify, sentence, useAgents, useRead, useWrite } from '@handline/app-data';
import { ArrowRight, Laptop, RotateCw, X } from 'lucide-react';
import { useEffect, useState } from 'react';
import { openOnScreen } from '#src/layout/openTab.tsx';
import { workspaceOf } from '#src/layout/kinds.tsx';
import { useDevices } from '#src/settings/data/devices.ts';
import { pickable } from '#src/settings/MachineItem.tsx';
import { Button } from '#src/ui/Button.tsx';
import { MenuItem } from '#src/ui/Menu.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { MoveDone } from '#src/workspace/MoveDone.tsx';
import { MovePick } from '#src/workspace/MovePick.tsx';
import { MoveSteps } from '#src/workspace/MoveSteps.tsx';
import {
  beginRun,
  clearRun,
  endRun,
  moveRunOf,
  moveWindowOpen,
  reasonOf,
  useMoveRun,
  windowClosed,
  windowOpened,
} from '#src/workspace/moveRun.ts';

/** Opens workspace ws's Move window, or the one open already. */
export function openMoveWindow(ws: string) {
  if (moveWindowOpen(ws)) return;
  void openModal<void>((close) => <MoveWindow ws={ws} close={close} />);
}

/** Opens workspace ws's Move window; null while no other machine that runs agents is switched On, and no move runs to look at. */
export function useOpenMove(ws: string): (() => void) | null {
  const w = useRead('workspaces.list', {}).data?.workspaces.find((x) => x.key === ws);
  const others = useDevices().rows.filter((r) => r.runner && r.node && r.on && r.node.id !== w?.machine);
  if (!w || (!others.length && !w.moving)) return null;
  return () => openMoveWindow(ws);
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

function MoveWindow({ ws, close }: { ws: string; close: Close<void> }) {
  const w = useRead('workspaces.list', {}).data?.workspaces.find((x) => x.key === ws);
  const run = useMoveRun(ws);
  const devices = useDevices().rows;
  const agents = (useAgents().data?.agents ?? []).filter((a) => a.workspace === ws);
  const move = useWrite('workspace.move');
  const cancel = useWrite('workspace.move.cancel');
  const from = w?.machine ?? null;
  const all = devices.filter((r) => r.runner && r.node && (r.on || r.node.id === from));
  const free = pickable(all).filter((r) => !r.behind && r.node?.id !== from);
  const rows = [...all.filter((r) => r.node?.id !== from), ...all.filter((r) => r.node?.id === from)];
  const [picked, setPicked] = useState<string | null>(free.length === 1 ? (free[0]?.id ?? null) : null);
  const to = free.find((r) => r.id === picked) ?? null;
  const fromName = all.find((r) => r.node?.id === from)?.name ?? 'where it was';
  useEffect(() => {
    windowOpened(ws);
    return () => {
      windowClosed(ws);
      if (moveRunOf(ws)?.phase !== 'running') clearRun(ws);
    };
  }, [ws]);
  if (!w) return null;
  const name = w.name;
  const failed = (e: unknown) => {
    const said = sentence(classify(e));
    // A move he cancelled is not a failure: nothing to show but the picker again.
    if (/was cancelled/.test(said)) clearRun(ws);
    else endRun(ws, 'failed', reasonOf(said));
  };
  const go = () => {
    if (!to) return;
    const machine = to.node?.id ?? to.id;
    beginRun(ws, { name, fromName, to: machine, toName: to.name, device: to.id, agents: agents.length });
    move.mutateAsync({ workspace: ws, machine }).then(
      () => endRun(ws, 'done'),
      (e: unknown) => failed(e),
    );
  };
  const stays = run ? `${name} stays on ${run.fromName}. Nothing was left on ${run.toName}.` : ''; // copy-ok: the agreed failure line
  const openHome = () => {
    close();
    openOnScreen(workspaceOf(ws));
  };
  const toName = run?.toName ?? devices.find((r) => r.node?.id === w.moving?.to)?.name ?? 'another device';
  if (run?.phase === 'failed')
    return (
      <ModalFrame
        size="window"
        title={`${name} did not move`}
        onClose={() => close()}
        footer={
          <Button variant="primary" icon={<RotateCw />} onClick={() => clearRun(ws)}>
            Try again
          </Button>
        }
      >
        <div className="min-h-64">
          <MoveSteps run={run} failed />
          <p className="pt-2 pl-7 text-muted">{stays}</p>
        </div>
      </ModalFrame>
    );
  const canCancel = !w.moving || w.moving.stage === 'wait';
  if (w.moving || run?.phase === 'running')
    return (
      <ModalFrame
        size="window"
        title={`Moving ${name} to ${toName}`}
        onClose={() => close()}
        footer={
          <div className="flex w-full items-center justify-between gap-4">
            <span className="text-sm text-muted">{canCancel ? '' : 'Agents wait until it is done'}</span>
            <Button icon={<X />} disabled={!canCancel} busy={cancel.isPending} onClick={() => cancel.mutate({ workspace: ws })}>
              Cancel move
            </Button>
          </div>
        }
      >
        <div className="min-h-64">
          <MoveSteps run={run} moving={w.moving} />
        </div>
      </ModalFrame>
    );
  if (run?.phase === 'done')
    return (
      <ModalFrame
        size="window"
        title={`${name} moved to ${run.toName}`}
        onClose={() => close()}
        footer={
          <Button variant="primary" icon={<ArrowRight />} onClick={openHome}>
            {`Open ${name}`}
          </Button>
        }
      >
        <div className="min-h-64">
          <MoveDone ws={ws} run={run} close={() => close()} />
        </div>
      </ModalFrame>
    );
  const folders = w.folders.length;
  return (
    <ModalFrame
      size="window"
      title={`Move ${name}`}
      onClose={() => close()}
      footer={
        <div className="flex w-full items-center justify-between gap-4">
          <span className="text-sm text-muted">{`${agents.length} ${agents.length === 1 ? 'agent' : 'agents'} · ${folders} ${folders === 1 ? 'folder' : 'folders'}`}</span>
          <Button variant="primary" icon={<ArrowRight />} className="min-w-44" disabled={!to} onClick={go}>
            {to ? `Move to ${to.name}` : 'Move'}
          </Button>
        </div>
      }
    >
      <MovePick rows={rows} from={from} free={free} picked={picked} workspace={name} pick={setPicked} />
    </ModalFrame>
  );
}
