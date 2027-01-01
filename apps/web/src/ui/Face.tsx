// Someone in a task: their face (an agent's Town figure, else the initial in a circle) and name, the one look for a writer or an owner wherever a task shows one.
// An agent's face carries its state as a dot at the bottom right; a person's has none.
import { nameOf, ACTIVITY_WORD, activityOf, type Activity } from '@handline/app-core/shared';
import type { AgentLook } from '@handline/client';
import { useAgents, useDirectory, useNameOf, useOwnerOf, useRead, type ReadResult } from '@handline/app-data';
import { useRest } from '@handline/app-react';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { goAgent } from '#src/layout/openTab.tsx';
import { spaceOf, useCluster } from '#src/connection/clusters.tsx';
import { useCallback, useMemo, type MouseEvent, type ReactNode } from 'react';
import { Face as Figure, looksOf } from '#src/town/mode.tsx';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import { useAccountLabel } from '#src/usage/AccountName.tsx';

// @sort-keys
const DOT: Record<Activity, string> = {
  asleep: 'border-2 border-muted bg-bg',
  error: 'bg-danger',
  held: 'bg-muted',
  resting: 'bg-muted',
  waking: 'bg-success animate-pulse',
  working: 'bg-success',
  you: 'bg-warning',
};

const looksCache = new WeakMap<object, ReturnType<typeof looksOf>>();

/** What a face draws of an agent: its state and when its prompt cache ends, and its look. Taken from the list by a constant function
 *  per key, so another agent's news, or this one's own unread count, redraws no face. Seats are not listed, as in useAgents. */
function useFace(key: string) {
  const pick = useCallback(
    ({ agents }: NonNullable<ReadResult<'agents.list'>['data']>) => {
      const agent = agents.find((a) => a.key === key && !a.hired_from);
      if (!agent) return null;
      let looks = looksCache.get(agents);
      if (!looks) looksCache.set(agents, (looks = looksOf(agents)));
      return { act: activityOf(agent), until: agent.cache_until, look: looks.get(key) };
    },
    [key],
  );
  return useRead('agents.list', {}, { select: pick }).data ?? null;
}

/** An agent's state, or null for a person (or an agent not listed). */
function useActivity(key: string): Activity | null {
  const face = useFace(key);
  const act = useRest(face?.act ?? 'asleep', face?.until);
  return face ? act : null;
}

/** Whether `who` is an agent's own key: a person's, a seat's or a gone agent's is not. */
const useIsAgent = (who: string) => useDirectory().agents.some((a) => a.key === who && !a.hired_from);

/** An agent's face or name, or both: a click brings up its workspace, as its sidebar row does (Cmd opens its chat in a tab, a drag
 *  places it). Inside a clickable card it takes the click for itself. A person's is not a link. */
export function AgentLink({ who: key, mine, className, children }: { who: string; mine: boolean; className: string; children: ReactNode }) {
  const who = useOwnerOf()(key);
  const agent = useIsAgent(who);
  // Gone to in the cluster the face is drawn in: a joined one's agent key carries it.
  const cluster = useCluster();
  const open = useOpenable(agent && !mine ? chatOf(who) : null, { here: () => goAgent(spaceOf(cluster, who)) });
  if (mine || !agent) return <span className={className}>{children}</span>;
  const openFace = (e: MouseEvent) => {
    e.stopPropagation();
    open.onClick(e);
  };
  return (
    <span role="link" tabIndex={0} {...open} onClick={openFace} className={`cursor-pointer rounded hover:bg-hover/30 ${className}`}>
      {children}
    </span>
  );
}

/** What each agent is drawn as, in Town too; undefined for a person or an agent not listed. */
export function useAgentLook(): (key: string) => AgentLook | undefined {
  const agents = useAgents().data?.agents;
  const looks = useMemo(() => looksOf(agents ?? []), [agents]);
  return (key) => looks.get(key);
}

/** An agent's Town face in a circle, the initial for a person or an unknown agent, and an agent's state dot. `size` 16 for a tight row. */
export function Mark({ who: key, mine = false, size = 24, state }: { who: string; mine?: boolean; size?: 16 | 24; state?: Activity }) {
  const who = useOwnerOf()(key); // a seat draws as its agent
  const name = useNameOf()(who);
  const drawn = useActivity(who);
  // `state`: a helper's own, where the face stands for the helper and not for its agent.
  const act = state ?? drawn;
  const look = useFace(who)?.look;
  const box = size === 16 ? 'size-4' : 'size-6';
  return (
    // Its own size, so a row that stretches its children (a comment's) does not move the dot down with it.
    <span className={`relative ${box} shrink-0`}>
      {look && !mine ? (
        <span className="grid size-full place-items-center overflow-hidden rounded-full bg-hover">
          <Figure look={look} size={size} />
        </span>
      ) : (
        <span
          className={`grid size-full place-items-center rounded-full text-xs font-semibold text-accent-fg ${mine ? 'bg-accent' : 'bg-muted'}`}
        >
          {(name[0] ?? '?').toUpperCase()}
        </span>
      )}
      {act && !mine && (
        <span
          role="img"
          aria-label={ACTIVITY_WORD[act]}
          title={ACTIVITY_WORD[act]}
          className={`absolute -right-0.5 -bottom-0.5 ${size === 16 ? 'size-2' : 'size-2.5'} rounded-full ring-2 ring-bg ${DOT[act]}`}
        />
      )}
    </span>
  );
}

/** What hovering an agent shows: its face and name, its state, the task it holds and the account it runs on. */
export function AgentCard({ who }: { who: string }) {
  const nameOf = useNameOf();
  const accountLabel = useAccountLabel();
  const agent = useAgents().data?.agents.find((a) => a.key === who);
  const act = useActivity(who);
  if (!agent) return null;
  return (
    <div className="flex min-w-48 flex-col gap-1 px-2 py-1.5 text-xs">
      <span className="flex items-center gap-2 text-sm font-medium text-fg">
        <Mark who={who} />
        {nameOf(who)}
      </span>
      {act && <span className="text-muted">{ACTIVITY_WORD[act]}</span>}
      {agent.task && (
        <span className="truncate text-fg">
          <span className="text-muted">T{agent.task.id}</span> {agent.task.title}
        </span>
      )}
      {agent.account && <span className="text-muted">{accountLabel(agent.account)}</span>}
    </div>
  );
}

/** `trigger` with the agent's card on hover or focus; a person's or an unknown agent's shows none. */
export function AgentHover({ who: key, children }: { who: string; children: ReactNode }) {
  const who = useOwnerOf()(key);
  const agent = useIsAgent(who);
  return (
    <HoverCard trigger={<span className="inline-flex min-w-0">{children}</span>} off={!agent} side="top">
      <AgentCard who={who} />
    </HoverCard>
  );
}

const nameText = (name: string, mine: boolean) => (mine ? 'You' : name);

/** An agent's key from its name or key as written after an @, or null. */
export function useAgentByName(): (word: string) => string | null {
  const d = useDirectory();
  return (word: string) => {
    const w = word.toLowerCase();
    return d.agents.find((a) => a.key.toLowerCase() === w || nameOf(d, a.key).toLowerCase() === w)?.key ?? null;
  };
}

/** An agent named in text (@name): marked as a mention, and a link to it like its face. */
export function Mention({ who }: { who: string }) {
  const name = useNameOf()(who);
  return (
    <AgentLink who={who} mine={false} className="rounded bg-accent/10 px-1 text-accent">
      @{name}
    </AgentLink>
  );
}

/** The face alone: `who` is an agent's key or a person's; `mine` paints it the founder's blue and names them You. */
export function Face({ who, mine = false }: { who: string; mine?: boolean }) {
  return (
    <AgentHover who={mine ? '' : who}>
      <AgentLink who={who} mine={mine} className="grid size-6 shrink-0 rounded-full">
        <Mark who={who} mine={mine} />
      </AgentLink>
    </AgentHover>
  );
}

/** The name alone. */
export function Name({ who, mine = false, className = '' }: { who: string; mine?: boolean; className?: string }) {
  const name = useNameOf()(who);
  return (
    <AgentLink who={who} mine={mine} className={`-mx-1 truncate px-1 ${className}`}>
      {nameText(name, mine)}
    </AgentLink>
  );
}

/** The face and the name beside it, one link. */
export function FaceName({ who, mine = false, className = '' }: { who: string; mine?: boolean; className?: string }) {
  const name = useNameOf()(who);
  return (
    <AgentHover who={mine ? '' : who}>
      <AgentLink who={who} mine={mine} className={`-mx-1 inline-flex min-w-0 items-center gap-1.5 px-1 ${className}`}>
        <Mark who={who} mine={mine} />
        <span className="truncate">{nameText(name, mine)}</span>
      </AgentLink>
    </AgentHover>
  );
}
