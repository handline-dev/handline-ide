import type { ReactNode } from 'react';
import { Hourglass, Pause } from 'lucide-react';
import { useAccounts, useAgentDetail, useAgents, useNameOf } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { AgentView } from '@handline/client';
import { type Activity, activityOf } from '@handline/app-core/shared';
import { holdLine, markActOf, restarting, waitsOf } from '#src/layout/agentList.ts';
import { WaitsFoot } from '#src/chat/agent/WaitsList.tsx';
import { useAskPins } from '#src/chat/agent/AskPins.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { Dots } from '#src/chat/Dots.tsx';
import { Linked } from '#src/ui/Markdown.tsx';

/** Whether the agent's account needs a login: the card's Log in. One the daemon names (`needs_login`) has its own card over the message box. */
export function useNeedsLogin(a: Pick<AgentView, 'account' | 'needs_login'> | undefined, act: string | null) {
  const accounts = useAccounts().data?.accounts;
  return act === 'error' && !a?.needs_login && accounts?.find((x) => x.name === a?.account)?.login_state === 'needs_login';
}

/** While working with background jobs and no other hold line: how many. */
function jobsLine(a: { background?: unknown[] }, act: string | null) {
  const n = a.background?.length ?? 0;
  return act === 'working' && n > 0 ? `Waiting on ${n} background ${n === 1 ? 'job' : 'jobs'}` : null;
}

/** A wait by design, for the foot's dots row while the turn is still: its mark and its line; null when the card says it. */
export function useHoldLine(agent: string) {
  const a = useAgents().data?.agents.find((x) => x.key === agent);
  const me = useMe();
  const nameOf = useNameOf();
  const act = a ? activityOf(a) : null;
  const login = useNeedsLogin(a, act);
  const asked = !!useAgentDetail(agent).data?.prompt; // the prompt card says it
  const line =
    a &&
    !restarting(a) &&
    (a.status?.reason === 'retry'
      ? null
      : act === 'waking'
        ? wakingLine(a, nameOf(agent))
        : (loadLine(a) ?? holdLine(a) ?? jobsLine(a, act))); // a restart shows in the turn's row already
  const waits = a ? waitsOf(a) : null;
  const pinned = useAskPins(agent).length > 0;
  const asksLogin = login || !!a?.needs_login; // a card of its own
  const shownElsewhere = asked || asksLogin || pinned || a?.needs_you?.source === 'daemon';
  if (a && waits && !shownElsewhere) return { act: markActOf(a, me), line: (<WaitsFoot agent={agent} tasks={waits} />) as ReactNode };
  if (!a || !act || !line || shownElsewhere) return null;
  return { act, line: (<Linked text={line} />) as ReactNode };
}

/** Held back for its machine's load: the daemon's first sentence only ("Waiting: Mac mini is at its CPU limit"), where the dots would be. */
const loadLine = (a: { status?: { reason: string; text: string } | null }) =>
  a.status?.reason === 'load'
    ? a.status.text
        .trim()
        .split(/(?<=\.)\s/)[0]
        .replace(/\.$/, '') || null
    : null;

/** A closed agent a message woke, until the message is typed: who, and the daemon's step. */
const wakingLine = (a: Parameters<typeof holdLine>[0], name: string) => [`Waking ${name}…`, holdLine(a)].filter(Boolean).join(' · ');

/** Over a task's comment box while its holder wakes for the comment: the chat foot's mark and words. */
export function WakeLine({ agent }: { agent: string }) {
  const hold = useHoldLine(agent);
  if (hold?.act !== 'waking') return null;
  return (
    <span role="status" className="flex items-center gap-2 text-xs text-muted">
      <span className="grid size-4 shrink-0 place-items-center">
        <ActivityIcon act="waking" />
      </span>
      <span className="min-w-0 truncate">{hold.line}</span>
    </span>
  );
}

/** The states whose mark is empty (a rest in the sidebar): at the foot, in the dots' place, they show the hourglass; a hold keeps its pause. */
const MARKLESS: ReadonlySet<Activity> = new Set(['resting', 'asleep']);

/** The chat foot's row, always there so nothing moves: while the turn runs and before its row shows, the dots with any restart; while
 * it is still, what the agent waits on, with its mark in the dots' place. */
export function FootRow({
  busy,
  hold,
  restart,
  move,
}: {
  /** A move under way, drawn as its ring in place of the restart's words. */
  move?: ReactNode;
  busy: boolean;
  hold: ReturnType<typeof useHoldLine>;
  restart: string | null;
}) {
  return (
    <div className={`h-5 transition-opacity ${busy || hold ? 'opacity-100' : 'opacity-0'}`} aria-hidden={!busy && !hold}>
      {!busy && hold ? (
        <span className="flex items-center gap-2 text-xs text-muted">
          <span className="grid size-4 shrink-0 place-items-center">
            {hold.act === 'held' ? (
              <Pause size={14} aria-label="Paused" />
            ) : MARKLESS.has(hold.act) ? (
              <Hourglass size={14} aria-hidden />
            ) : (
              <ActivityIcon act={hold.act} />
            )}
          </span>
          <span className="min-w-0 truncate">{hold.line}</span>
        </span>
      ) : move ? (
        move
      ) : (
        <span className="flex items-center gap-2">
          <Dots />
          {restart && <span className="min-w-0 truncate text-xs font-medium text-fg">{restart}</span>}
        </span>
      )}
    </div>
  );
}
