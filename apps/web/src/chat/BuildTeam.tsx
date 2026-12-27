/* eslint-disable handline/copy -- the approved words of the empty chats, which the design writes as sentences */
// A lead alone on its team, before its first message: the way to build the team, by a template picked from the shipped ones.
import { useRead, useWrite } from '@handline/app-data';
import { ChevronRight, Users } from 'lucide-react';
import { openTeamTemplates } from '#src/teams/TeamTemplates.tsx';

export function BuildTeam({ workspace }: { workspace: string }) {
  const templates = useRead('team.templates', {});
  const create = useWrite('agent.create', undefined, { inline: true });
  // The template's first agent is its lead, which the workspace already has: the others are hired, no schedule turned on.
  const hire = async (key: string) => {
    const team = templates.data?.teams.find((t) => t.key === key);
    for (const { job, name } of team?.agents.slice(1) ?? []) {
      await create.mutateAsync({ workspace, template: key, job, ...(name ? { name } : {}) });
    }
  };
  return (
    <section aria-label="Build your team" className="flex w-full max-w-lg flex-col gap-2 text-left">
      <p className="text-xs text-muted">Build your team</p>
      <div className="grid gap-2">
        <button
          type="button"
          onClick={() => void openTeamTemplates({ onUse: hire })}
          className="flex items-center gap-3 rounded-md border border-border px-3 py-3 text-left"
        >
          <Users size={16} className="shrink-0 text-muted" aria-hidden />
          <span className="min-w-0 flex-1">
            <span className="block text-sm font-medium">Pick a team template</span>
            <span className="block truncate text-xs text-muted">Small to large, by kind of work</span>
          </span>
          <ChevronRight size={14} className="shrink-0 text-muted" aria-hidden />
        </button>
      </div>
      <p className="text-xs text-muted">Nobody runs until you give the team its first job.</p>
    </section>
  );
}
