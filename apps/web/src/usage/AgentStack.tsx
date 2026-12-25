import { Mark } from '#src/ui/Face.tsx';
import { foldSeats, type FoldedAgent, activityOf } from '@handline/app-core/shared';
import { useNameOf, useRead } from '@handline/app-data';
import type { Account } from '@handline/client';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { HoverCard } from '#src/ui/HoverCard.tsx';

/** At most this many circles in the stack, a +N one included. */
const SHOWN = 6;

/** The agents on an account folded one per agent (its temps on its circle), working ones first, and how many sessions work. */
export function useAccountAgents(a: Account): { ordered: FoldedAgent[]; working: number } {
  const all = useRead('agents.list', {}).data?.agents ?? []; // temps too: they run on the account under their agent's name
  const views = new Map(all.map((x) => [x.key, x]));
  const busy = (k: string) => {
    const v = views.get(k);
    return !!v && activityOf(v) === 'working';
  };
  const folded = foldSeats({ agents: all }, a.agents, busy);
  const working = folded.reduce((n, f) => n + f.working, 0);
  return { ordered: [...folded.filter((f) => f.working), ...folded.filter((f) => !f.working)], working };
}

/** The agents as Town faces, ringed while one works; past SHOWN the rest is a count. Hover lists every agent, each opening its chat. */
export function AgentStack({ ordered }: { ordered: FoldedAgent[] }) {
  const shown = ordered.length > SHOWN ? ordered.slice(0, SHOWN - 1) : ordered;
  const more = ordered.length - shown.length;
  return (
    <HoverCard
      align="end"
      trigger={
        <div className="flex">
          {shown.map((f) => (
            <span key={f.key} className={`relative -mr-1 flex rounded-full ring-2 ${f.working ? 'ring-accent' : 'ring-bg'}`}>
              <Mark who={f.key} />
              {f.sessions > 1 && (
                <span className="absolute -top-2 -right-1.5 z-10 grid h-4 min-w-4 place-items-center rounded-full border border-bg bg-fg px-0.5 text-xs leading-none font-normal text-bg tabular-nums">
                  {f.sessions}
                </span>
              )}
            </span>
          ))}
          {more > 0 && (
            <span className="grid h-6 place-items-center rounded-full border-2 border-bg bg-hover px-1.5 text-xs text-muted tabular-nums">
              +{more}
            </span>
          )}
        </div>
      }
    >
      <ul className="flex max-h-64 flex-col overflow-y-auto">
        {ordered.map((f) => (
          <AgentLink key={f.key} agent={f} />
        ))}
      </ul>
    </HoverCard>
  );
}

/** What an agent's row says: "working", "3 working" when several of its sessions do, "4 sessions" when several run and none works. */
const doing = (f: FoldedAgent) =>
  f.working > 1 ? `${f.working} working` : f.working ? 'working' : f.sessions > 1 ? `${f.sessions} sessions` : '';

/** One agent in an account's list: its name and whether it works now; a click opens its chat the app's way. */
function AgentLink({ agent }: { agent: FoldedAgent }) {
  const open = useOpenable(chatOf(agent.key));
  const nameOf = useNameOf();
  return (
    <li>
      <button type="button" {...open} className="flex w-full items-center gap-2 px-3 py-1 text-left text-xs text-fg hover:bg-hover">
        <Mark who={agent.key} size={16} />
        <span className="min-w-0 flex-1 truncate">{nameOf(agent.key)}</span>
        {doing(agent) && <span className="text-muted tabular-nums">{doing(agent)}</span>}
      </button>
    </li>
  );
}
