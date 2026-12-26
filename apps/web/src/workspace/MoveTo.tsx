// A workspace's Move to: one window through the whole move. It lists the machines that can take the workspace and starts the move on the
// one picked, shows each stage as the daemon reports it, then where the agents are, or why the move stopped. Closed, the move goes on:
// the workspace's row and the status bar show it and open the window again.
import { classify, sentence, useAgents, useRead, useWrite } from '@handline/app-data';
import { ArrowRight, Ban, Laptop, RotateCw, X } from 'lucide-react';
import { useEffect, useState } from 'react';
import { openOnScreen } from '#src/layout/openTab.tsx';
import { workspaceOf } from '#src/layout/kinds.tsx';
import { useDevices } from '#src/settings/data/devices.ts';
import { pickable } from '#src/settings/MachineItem.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { MenuItem } from '#src/ui/Menu.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { MoveDone } from '#src/workspace/MoveDone.tsx';
import { MovePick } from '#src/workspace/MovePick.tsx';
import { failedMove } from '#src/workspace/MoveStatus.tsx';
import { MoveSteps } from '#src/workspace/MoveSteps.tsx';
import {
  beginRun,
  STAGES,
  type MoveRun,
  clearRun,
  endRun,
  moveRunOf,
  moveWindowOpen,
  reasonOf,
  useMoveRun,
  windowClosed,
  windowOpened,
} from '#src/workspace/moveRun.ts';

/** What the failed window says stayed as it was; where the move began is known only to the window that began it. */
function staysLine(name: string, run?: MoveRun): string {
  if (!run) return `${name} stays where it was and its agents kept working.`; // copy-ok: the agreed failure line
  return `${name} stays on ${run.fromName} and its agents kept working. Nothing was left on ${run.toName}.`; // copy-ok: the agreed failure line
}

/** What the picker says after a cancelled move. */
const cancelledLine = (name: string, machine: string) => `Move cancelled. ${name} stays on ${machine} and its agents are back at work.`; // copy-ok: the agreed cancelled line

/** A reason's first sentence, for the card's one plain line. */
const firstLine = (said: string) => said.match(/^.*?[.!?](?=\s|$)/)?.[0] ?? said;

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
  const live = useMoveRun(ws);
  const [retry, setRetry] = useState(false);
  // Set when this window's move was cancelled: the picker says so, with where the workspace stayed.
  const [cancelled, setCancelled] = useState<string | null>(null);
  // From the press until the move has stopped, the Cancel button reads Cancelling….
  const [cancelling, setCancelling] = useState(false);
  const cancelCall = useAction();
  const devices = useDevices().rows;
  const agents = (useAgents().data?.agents ?? []).filter((a) => a.workspace === ws);
  const move = useWrite('workspace.move');
  const cancel = useWrite('action.cancel');
  const moveNow = useWrite('workspace.move.now');
  const dismiss = useWrite('action.dismiss');
  const dismissing = useAction();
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
  // A failed move the daemon still holds (this window was closed, or opened after a restart) reads as the run that stopped.
  const held = failedMove(w);
  const stage = STAGES.find((s) => s === held?.stage);
  const run: MoveRun | undefined =
    live ??
    (held && !retry
      ? {
          name,
          fromName: 'where it was',
          to: '',
          toName: 'another device',
          device: '',
          agents: 0,
          phase: 'failed',
          reason: held.said,
          seen: {},
          at: stage,
        }
      : undefined);
  const failed = (e: unknown) => {
    const said = sentence(classify(e));
    // A move he cancelled is not a failure: nothing to show but the picker again.
    if (/was cancelled/.test(said)) {
      setCancelled(run?.fromName ?? fromName);
      setCancelling(false);
      clearRun(ws);
    } else endRun(ws, 'failed', reasonOf(said));
  };
  const go = () => {
    if (!to) return;
    const machine = to.node?.id ?? to.id;
    beginRun(ws, { name, fromName, to: machine, toName: to.name, device: to.id, agents: agents.length });
    // wait: the window ends its run when the call does, until the move's own row drives it
    move.mutateAsync({ workspace: ws, machine, wait: true }).then(
      () => endRun(ws, 'done'),
      (e: unknown) => failed(e),
    );
  };
  const cancelMove = () => {
    const id = w?.last_action?.id;
    if (id === undefined) return;
    setCancelling(true);
    void cancelCall.go(() => cancel.mutateAsync({ id })).then((sent) => !sent && setCancelling(false));
  };
  const stays = run ? staysLine(name, live ? run : undefined) : '';
  const openHome = () => {
    close();
    openOnScreen(workspaceOf(ws));
  };
  const toName = run?.toName ?? devices.find((r) => r.node?.id === w.moving?.to)?.name ?? 'another device';
  const dismissIt = () =>
    void dismissing.go(async () => {
      if (held) await dismiss.mutateAsync({ action: held.id });
      clearRun(ws);
      close();
    });
  if (run?.phase === 'failed')
    return (
      <ModalFrame
        size="window"
        title={`${name} didn't move`}
        onClose={() => close()}
        error={{ line: firstLine(run.reason ?? ''), details: run.reason }}
        footer={
          <div className="flex w-full items-center justify-end gap-2">
            {held && (
              <Button icon={<X />} busy={dismissing.busy} onClick={dismissIt}>
                Dismiss
              </Button>
            )}
            <Button variant="primary" icon={<RotateCw />} onClick={() => (live ? clearRun(ws) : setRetry(true))}>
              Try again
            </Button>
          </div>
        }
      >
        <div>
          <MoveSteps run={run} failed />
          <p className="py-2 pl-7 text-muted">{stays}</p>
        </div>
      </ModalFrame>
    );
  if (w.moving || run?.phase === 'running')
    return (
      <ModalFrame
        size="window"
        title={`Moving ${name} to ${toName}`}
        onClose={() => close()}
        footer={
          <div className="flex w-full items-center justify-end gap-4">
            <Button icon={<X />} busy={cancelling} onClick={cancelMove}>
              {cancelling ? 'Cancelling…' : 'Cancel'}
            </Button>
          </div>
        }
      >
        <div>
          <MoveSteps run={run} moving={w.moving} onMoveNow={{ go: () => moveNow.mutate({ workspace: ws }), busy: moveNow.isPending }} />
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
        <div>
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
      {cancelled && (
        <p className="flex items-center gap-2 pb-3 text-sm text-muted">
          <Ban size={14} className="shrink-0" />
          {cancelledLine(name, cancelled)}
        </p>
      )}
      <MovePick rows={rows} from={from} free={free} picked={picked} workspace={name} pick={setPicked} />
    </ModalFrame>
  );
}
