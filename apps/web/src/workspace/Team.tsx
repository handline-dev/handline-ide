// The workspace's agents: a face per agent with its state and the task it works on, those not at work dimmed; grouped under their groups'
// names, those in no group first.
import { byGroup } from '@handline/app-core/shared';
import { useNameOf } from '@handline/app-data';
import type { AgentView as Agent, Workspace } from '@handline/client';
import { Crown } from 'lucide-react';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { ACTIVITY_WORD } from '@handline/app-core/shared';
import { markActOf } from '#src/layout/agentList.ts';
import { useRest } from '@handline/app-react';
import { useMe } from '@handline/app-react';
import { useAgentLook } from '#src/ui/Face.tsx';
import { Face as Figure } from '#src/town/mode.tsx';

function Head({ who, size, dim }: { who: string; size: number; dim: boolean }) {
  const look = useAgentLook()(who);
  return (
    <span
      className={`grid shrink-0 place-items-center overflow-hidden rounded-full bg-hover ${dim ? 'opacity-50 grayscale' : ''}`}
      style={{ width: size, height: size }}
    >
      {look && <Figure look={look} size={size} whole />}
    </span>
  );
}

function Card({ a, lead }: { a: Agent; lead: boolean }) {
  const nameOf = useNameOf();
  const open = useOpenable(chatOf(a.key));
  const me = useMe();
  const act = useRest(markActOf(a, me), a.cache_until);
  const on = act === 'working' || act === 'waking' || act === 'you' || act === 'error';
  return (
    <button
      type="button"
      data-enter-row
      {...open}
      className="flex min-w-0 items-center gap-3 text-left outline-none focus-visible:underline"
    >
      <Head who={a.key} size={48} dim={!on} />
      <span className="flex min-w-0 flex-col gap-0.5 text-sm">
        <span className="flex items-center gap-1 truncate">
          {lead && <Crown size={12} className="shrink-0 text-warning-text" aria-label="Coordinator" />}
          <span className="truncate">{nameOf(a.key)}</span>
        </span>
        <span className="flex items-center gap-1 truncate text-xs text-muted">
          <ActivityIcon act={act} cacheUntil={a.cache_until} />
          {ACTIVITY_WORD[act]}
        </span>
        <span className={`truncate text-xs ${a.task ? 'text-fg' : 'text-muted'}`}>{a.task ? a.task.title : 'No task'}</span>
      </span>
    </button>
  );
}

function Faces({ agents, lead }: { agents: readonly Agent[]; lead?: string }) {
  return (
    <div className="grid grid-cols-2 gap-x-6 gap-y-4 @xl:grid-cols-3 @4xl:grid-cols-4">
      {agents.map((a) => (
        <Card key={a.key} a={a} lead={a.key === lead} />
      ))}
    </div>
  );
}

export function Team({ ws, agents }: { ws: Workspace; agents: readonly Agent[] }) {
  const lead = ws.lead ?? undefined;
  return (
    <div className="flex flex-col gap-4">
      {byGroup(ws, agents).map(({ group, agents: inIt }) => (
        <div key={group?.id ?? 'none'} className="flex flex-col gap-2">
          {group && <h3 className="text-xs text-muted">{group.name}</h3>}
          <Faces agents={inIt} lead={lead} />
        </div>
      ))}
    </div>
  );
}
