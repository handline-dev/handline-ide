/* eslint-disable handline/copy -- the approved words of the empty chats, which the design writes as sentences */
// An agent hired from a team template, before its first message: who it is, what it does, where its work comes from, and the schedules
// its template could run (off until a person turns one on).
import { useDirectory, useNameOf, useRead, useWrite } from '@handline/app-data';
import { nextWord } from '@handline/app-core/shared';
import { useNow } from '@handline/app-react';
import type { Methods } from '@handline/client';
import { Clock } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';

type Template = NonNullable<NonNullable<Methods['agents.list']['result']['agents'][number]>['template']>;
type Suggestion = Template['suggestions'][number];

const WORK_FROM: Record<Template['work_from'], string> = {
  lead: 'lead hands it tasks. You can also ask here.',
  schedule: 'Its schedule. You can also ask here.',
  person: 'You. Ask here.',
};

/** The template the agent was hired from; null for a lead, an agent made by hand, or one whose template is no longer shipped. */
export function useTemplateOf(agent: string): Template | null {
  const view = useRead('agents.list', {}).data?.agents.find((a) => a.key === agent && !a.hired_from);
  return view?.template ?? null;
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex gap-4 border-t border-border py-2.5">
      <span className="w-24 shrink-0 text-muted">{label}</span>
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  );
}

function Could({ agent, suggestion, next, again }: { agent: string; suggestion: Suggestion; next: string | undefined; again: () => void }) {
  const adopt = useWrite('schedule.adopt', agent);
  return (
    <div className="flex items-center gap-3 py-1">
      <div className="min-w-0 flex-1">
        <p className="text-sm">{suggestion.sentence}</p>
        <p className="truncate text-xs text-muted">{suggestion.message}</p>
      </div>
      {suggestion.on ? (
        <span className="flex shrink-0 items-center gap-1 text-xs text-muted">
          <Clock size={12} aria-hidden />
          {next ?? 'On'}
        </span>
      ) : (
        <Button size="sm" busy={adopt.isPending} onClick={() => adopt.mutate({ agent, suggestion: suggestion.id }, { onSuccess: again })}>
          Turn on
        </Button>
      )}
    </div>
  );
}

export function OpeningAgent({ agent, template }: { agent: string; template: Template }) {
  const d = useDirectory();
  const nameOf = useNameOf();
  const now = useNow();
  const ws = d.agents.find((a) => a.key === agent)?.workspace;
  const teams = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === ws)?.teams;
  const teamId = useRead('agents.list', {}).data?.agents.find((a) => a.key === agent)?.team;
  const team = teams?.find((t) => t.id === teamId)?.name;
  const read = useRead('schedules.list', { agent });
  const schedules = read.data?.schedules ?? [];
  const nextOf = (id: string) => {
    const at = schedules.find((s) => s.id === id)?.upcoming?.[0];
    return at ? nextWord(at, now) : undefined;
  };
  const { suggestions } = template;
  const allOn = suggestions.length > 0 && suggestions.every((s) => s.on);
  return (
    <>
      <h2 className="text-lg font-medium text-fg">{nameOf(agent)}</h2>
      <p className="-mt-2 text-sm text-muted">{team ? `${template.title} on the ${team} team` : template.title}</p>
      <div className="w-full max-w-lg border-b border-border text-left text-sm">
        <Row label="Does">{template.does}</Row>
        <Row label="Works from">{WORK_FROM[template.work_from]}</Row>
        {suggestions.length > 0 && (
          <Row label={allOn ? 'Schedule' : 'Could run'}>
            {suggestions.map((s) => (
              <Could key={s.id} agent={agent} suggestion={s} next={nextOf(s.id)} again={() => void read.refetch()} />
            ))}
          </Row>
        )}
      </div>
      {suggestions.some((s) => !s.on) && <p className="text-xs text-muted">A schedule spends tokens only when it runs.</p>}
    </>
  );
}
