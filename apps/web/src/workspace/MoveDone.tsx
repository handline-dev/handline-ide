// The Move window once the workspace has moved: where its agents are, and the agents that wait for a login there.
import { agentsWait, toolName, useAgents, useNameOf } from '@handline/app-data';
import { ArrowRight, Check, KeyRound } from 'lucide-react';
import { lightLoginNeeds } from '#src/settings/data/litDevice.ts';
import { openSettings } from '#src/settings/open.ts';
import type { MoveRun } from '#src/workspace/moveRun.ts';

/** The workspace's agents that cannot start on the machine for want of a login, as a soft line with the way to Settings. */
export function LoginWait({ ws, run, close }: { ws: string; run: MoveRun; close: () => void }) {
  const nameOf = useNameOf(ws);
  const waiting = (useAgents().data?.agents ?? []).filter((a) => a.workspace === ws && a.needs_login);
  if (!waiting.length) return null;
  const tools = [...new Set(waiting.map((a) => toolName(a.needs_login?.vendor ?? '')))].join(' and ');
  const open = () => {
    close();
    openSettings({ section: 'devices', device: run.device });
    lightLoginNeeds(run.device);
  };
  return (
    <div className="mt-6 flex items-center gap-4 rounded-md bg-warning/10 px-5 py-4">
      <KeyRound size={16} className="shrink-0 text-warning-text" aria-hidden />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span>{`${agentsWait(waiting.length)} for a ${tools} login`}</span>
        <span className="text-xs text-muted">{`${waiting.map((a) => nameOf(a.key)).join(', ')} · on ${run.toName}`}</span>
      </span>
      <button type="button" onClick={open} className="flex shrink-0 items-center gap-1 text-sm text-accent hover:underline">
        Open Settings
        <ArrowRight size={14} aria-hidden />
      </button>
    </div>
  );
}

const next = 'Each starts there on its next turn.'; // copy-ok: the agreed done line

export function MoveDone({ ws, run, close }: { ws: string; run: MoveRun; close: () => void }) {
  return (
    <>
      <div className="flex items-start gap-4">
        <span className="grid size-8 shrink-0 place-items-center rounded-full bg-success/15 text-success">
          <Check size={16} aria-hidden />
        </span>
        <span className="flex flex-col gap-1">
          <span className="text-fg">{`${run.agents === 1 ? 'Its 1 agent is' : `All ${run.agents} agents are`} on ${run.toName}.`}</span>
          <span className="text-muted">{next}</span>
        </span>
      </div>
      <LoginWait ws={ws} run={run} close={close} />
    </>
  );
}
