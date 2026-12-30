// The picker's right pane: the team's Town still, what it is, who is on it and the plan it needs.
import { ChartColumn, Clock, CreditCard, Crown, GitMerge, Hammer, Maximize2, PenTool, Rocket, Server, User, Users } from 'lucide-react';
import { useState, type ComponentType, type ReactNode } from 'react';
import { TEAM_ICON } from '#src/teams/TeamList.tsx';
import type { TeamTemplate } from '#src/teams/templateSearch.ts';
import { ImageViewer } from '#src/viewer/ImageViewer.tsx';

const JOB_ICON: Record<string, ComponentType<{ size?: number; className?: string }>> = {
  lead: Crown,
  builder: Hammer,
  api: Server,
  architect: Server,
  service: Server,
  designer: PenTool,
  merger: GitMerge,
  release: Rocket,
  researcher: ChartColumn,
  analyst: ChartColumn,
};

export function TeamPane({ team }: { team: TeamTemplate }) {
  const Icon = TEAM_ICON[team.key] ?? User;
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto px-5 py-4">
      <Still team={team} />
      <div>
        <h3 className="flex items-center gap-2 text-base font-semibold">
          <Icon size={18} className="text-accent" />
          {team.title}
        </h3>
        <p className="pt-1 text-sm text-muted">{team.line}</p>
      </div>
      <Section icon={<Users size={14} className="text-muted" />} title="Team" note={`${team.agents.length} agents`}>
        <div className="rounded-xl border border-border p-3">
          {team.agents.map((agent) => (
            <AgentRow key={agent.job} agent={agent} />
          ))}
        </div>
      </Section>
      {team.plan && <PlanCard team={team} plan={team.plan} />}
    </div>
  );
}

function Still({ team }: { team: TeamTemplate }) {
  const [full, setFull] = useState(false);
  const url = `/team-templates/${team.picture}.png`;
  return (
    <div className="relative aspect-1240/460 w-full shrink-0 overflow-hidden rounded-xl border border-border">
      <img src={url} alt={`${team.title} at work in Town`} className="size-full object-cover" />
      <button
        type="button"
        aria-label="Full screen"
        onClick={() => setFull(true)}
        className="absolute top-2 right-2 grid size-7 place-items-center rounded-md bg-scrim text-fg"
      >
        <Maximize2 size={14} />
      </button>
      {full && <ImageViewer pictures={[{ url, name: team.title }]} onClose={() => setFull(false)} />}
    </div>
  );
}

function Section({ icon, title, note, children }: { icon: ReactNode; title: string; note?: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2">
      <h4 className="flex items-center gap-1.5 text-sm font-semibold">
        {icon}
        {title}
        {note && <span className="font-normal text-muted">{note}</span>}
      </h4>
      {children}
    </section>
  );
}

function AgentRow({ agent }: { agent: TeamTemplate['agents'][number] }) {
  const Icon = JOB_ICON[agent.job] ?? User;
  const name = agent.name || agent.title;
  const schedule = agent.schedules[0];
  return (
    <div className="border-t border-border py-2 first:border-t-0 first:pt-0 last:pb-0">
      <div className="flex min-w-0 items-center gap-2">
        <span className="grid size-6 shrink-0 place-items-center rounded-md bg-hover text-muted">
          <Icon size={13} />
        </span>
        <span className="text-sm font-medium">{name}</span>
        {agent.title !== name && <span className="text-xs text-muted">{agent.title}</span>}
        <span className="min-w-0 truncate text-xs text-muted">· {agent.does}</span>
      </div>
      {schedule && (
        <p className="flex items-center gap-1.5 pt-1 pl-8 text-xs">
          <Clock size={12} className="shrink-0 text-muted" />
          <span className="shrink-0 text-fg">{schedule.sentence}</span>
          <span className="min-w-0 truncate text-muted">· {schedule.message}</span>
        </p>
      )}
    </div>
  );
}

function PlanCard({ team, plan }: { team: TeamTemplate; plan: NonNullable<TeamTemplate['plan']> }) {
  const schedules = team.agents.reduce((sum, agent) => sum + agent.schedules.length, 0);
  return (
    <Section icon={<CreditCard size={14} className="text-muted" />} title="Plan you need">
      <div className="flex items-center gap-3 rounded-xl border border-border px-3 py-2.5">
        <div className="min-w-0 flex-1">
          <p className="text-sm font-medium">{plan.name} or more</p>
          <p className="text-xs text-muted">
            {/* The agreed copy, a sentence on purpose. */}
            {/* eslint-disable-next-line handline/copy */}
            Enough for {team.agents.length} agents and {schedules} {schedules === 1 ? 'schedule' : 'schedules'}. Schedules stay off until
            you turn them on.
          </p>
        </div>
        <p className="text-sm font-medium tabular-nums">
          ${plan.usd_month}
          <span className="font-normal text-muted">/month</span>
        </p>
      </div>
    </Section>
  );
}
