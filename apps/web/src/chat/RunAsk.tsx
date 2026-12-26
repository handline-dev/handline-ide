// A command an agent asked the founder to run, drawn like a comment where it was asked: the agent, the whole command, Run and Deny
// under it; once answered, one line saying how it ended. The task page and the agent's chat draw it the same.
import { commandSteps, runCommand, runOutcome, clockTime } from '@handline/app-core/shared';
import type { Proposal } from '@handline/client';
import { useRead } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import { CopyButton } from '#src/chat/MessageActions.tsx';
import { ProposalAnswers } from '#src/requests/TurnQuick.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { RunCard } from '#src/chat/RunCard.tsx';
import { RunFailedLine } from '#src/chat/RunFailedLine.tsx';
import { RunSecrets } from '#src/chat/RunSecrets.tsx';
import { Face, Name } from '#src/ui/Face.tsx';
import { InRequests } from '#src/chat/InRequests.tsx';
import { STATE } from '#src/ui/taskLook.tsx';

const Hand = STATE.waiting.icon;

/** `who` names the asker where several speak (a task page); its own chat leaves it out. `turn`: the run is the founder's open turn on
 *  the task, so its card is the ask: Your turn's hand, Run, and its answers in the card's head. */
export function RunAsk({ p, who, at, turn }: { p: Proposal; who?: string; at: string; turn?: boolean }) {
  const command = runCommand(p);
  const end = runOutcome(p);
  if (turn && !end) return <TurnRun p={p} who={who} at={at} command={command} />;
  if (end?.mark === 'fail' && !who) return <RunFailedLine p={p} end={end} at={at} command={command} />;
  return (
    <div data-proposal={p.id} className="flex gap-2.5 pb-3">
      {who && <Face who={who} />}
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <span className="flex flex-wrap items-baseline gap-x-2 text-sm">
          {who && <Name who={who} className="font-medium" />}
          <span className="text-xs text-muted">
            {end ? 'Asked you to run' : 'Asks you to run'} ·{' '}
            <time dateTime={at} title={clockTime(at)}>
              <Ago at={at} />
            </time>
          </span>
          {!end && <InRequests className="ml-auto self-center" />}
        </span>
        {end ? (
          <RunCard end={end} command={command} terminal={p.run?.terminal} proposal={p.id} rows={p.run?.output} secrets={p.run?.secrets} />
        ) : (
          <Waiting p={p} command={command} />
        )}
      </div>
    </div>
  );
}

/** The machine a run starts on, the daemon's own, named only when this app is not on it. */
function useRunsOn(): string | null {
  const t = useStore().client.hello?.transport;
  const remote = !!t && t !== 'local'; // a paired device comes in over the network
  const mdns = useRead('connection.addresses', {}).data?.addresses.find((a) => a.kind === 'mdns')?.host;
  return remote && mdns ? mdns.replace(/\.local$/, '') : null;
}

function Waiting({ p, command }: { p: Proposal; command: string }) {
  const on = useRunsOn();
  return (
    <>
      <div className="relative min-w-0 rounded-md border border-border bg-surface">
        <pre className="py-2 pr-10 pl-3 font-mono text-xs leading-5 [overflow-wrap:anywhere] whitespace-pre-wrap text-fg">
          {commandSteps(command)}
        </pre>
        <span className="absolute top-1 right-1">
          <CopyButton text={command} />
        </span>
      </div>
      <RunSecrets names={p.run?.secrets} />
      <div className="flex flex-wrap items-center gap-2">
        <ProposalAnswers id={p.id} runFirst />
        {p.run?.cwd && (
          <span className="min-w-0 font-mono text-xs break-all text-muted">{on ? `on ${on} · ${p.run.cwd}` : `in ${p.run.cwd}`}</span>
        )}
      </div>
    </>
  );
}

/** The run as the founder's turn on its task: the card's head carries the hand, Run and Deny / Allow on Your turn's ground. */
function TurnRun({ p, who, at, command }: { p: Proposal; who?: string; at: string; command: string }) {
  return (
    <div data-proposal={p.id} data-turn-open="" className="flex gap-2.5 pb-3">
      {who && <Face who={who} />}
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <span className="flex flex-wrap items-baseline gap-x-2 text-sm">
          {who && <Name who={who} className="font-medium" />}
          <span className="text-xs text-muted">
            Run ·{' '}
            <time dateTime={at} title={clockTime(at)}>
              <Ago at={at} />
            </time>
          </span>
        </span>
        <div className="flex min-w-0 flex-col overflow-hidden rounded-md border border-warning/40">
          <span className="flex min-h-10 items-center gap-2 bg-warning/10 py-1 pr-1.5 pl-3 text-sm">
            <Hand size={14} aria-hidden className="shrink-0 text-waiting" />
            <span className="font-medium text-waiting">Run</span>
            <span className="ml-auto flex shrink-0 items-center gap-2">
              <ProposalAnswers id={p.id} />
            </span>
          </span>
          <div className="relative min-w-0">
            <pre className="py-2 pr-10 pl-3 font-mono text-xs leading-5 [overflow-wrap:anywhere] whitespace-pre-wrap text-fg">
              {commandSteps(command)}
            </pre>
            <span className="absolute top-1 right-1">
              <CopyButton text={command} />
            </span>
          </div>
          <RunSecrets names={p.run?.secrets} className="mx-3 mb-2" />
        </div>
      </div>
    </div>
  );
}
