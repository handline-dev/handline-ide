/* eslint-disable handline/copy -- the approved words of the empty chats, which the design writes as sentences */
// A lead alone on its team, before its first message: the ways to build the team, one card each.
import { useFillDraft, useNameOf, useRead, useSuggestTeam, useWrite } from '@handline/app-data';
import { MessageSquarePlus, Users } from 'lucide-react';
import { ChoiceCard } from '#src/chat/ChoiceCard.tsx';
import { ContinueChat } from '#src/chat/ContinueChat.tsx';
import { openTeamTemplates, type Suggested } from '#src/teams/TeamTemplates.tsx';

const ASK = 'Look at this folder and propose a team for it: who does what, and which schedules to turn on.';

export function BuildTeam({ workspace, lead }: { workspace: string; lead: string }) {
  const suggest = useSuggestTeam(workspace);
  const templates = useRead('team.templates', {});
  const create = useWrite('agent.create', undefined, { inline: true });
  const fill = useFillDraft();
  // Named as the sidebar names it, inside its workspace: bare.
  const nameOf = useNameOf(workspace);
  // The template's first agent is its lead, which the workspace already has: the others are hired, no schedule turned on.
  const hire = async (key: string) => {
    const team = templates.data?.teams.find((t) => t.key === key);
    for (const { job, name } of team?.agents.slice(1) ?? []) {
      await create.mutateAsync({ workspace, template: key, job, ...(name ? { name } : {}) });
    }
  };
  // The closest template to the folders opens picked; while it is read or when it fails, the picker opens with nothing picked.
  const browse = async () => {
    const suggested: Suggested | undefined = await suggest();
    void openTeamTemplates({ onUse: hire, suggested });
  };
  // Writes the request in the box for the person to send; it is never sent from here.
  const ask = () => {
    fill(lead, ASK);
    requestAnimationFrame(() => document.querySelector<HTMLTextAreaElement>('textarea[placeholder^="Message"]')?.focus());
  };
  return (
    <section aria-label="Build your team" className="flex w-full max-w-lg flex-col gap-2 text-left">
      <ChoiceCard icon={Users} name="Browse team templates" line="Small to large, by kind of work" onClick={() => void browse()} />
      <ChoiceCard
        icon={MessageSquarePlus}
        name={`Ask ${nameOf(lead)} to build a team`}
        line="Writes the request in the box; you send it"
        onClick={ask}
      />
      <ContinueChat agent={lead} card />
    </section>
  );
}
