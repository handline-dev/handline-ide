import { activityOf } from '@handline/app-core/shared';
import { useDirectory, useRead } from '@handline/app-data';
import { ContinueChat } from '#src/chat/ContinueChat.tsx';
import { OpeningAgent, useTemplateOf } from '#src/chat/OpeningAgent.tsx';
import { BuildTeam } from '#src/chat/BuildTeam.tsx';
import { Mark } from '#src/ui/Face.tsx';

/** A chat with nothing said yet: the agent's face and one question, centred above the box. An agent hired from a team template says
 * who it is and when it works instead; a lead alone on its team offers to build the team. */
export function Opening({ agent }: { agent: string }) {
  const d = useDirectory();
  const helper = useRead('agents.list', {}).data?.agents.find((a) => a.key === agent && a.hired_from);
  const ws = d.agents.find((a) => a.key === agent)?.workspace;
  const workspace = d.workspaces.find((w) => w.key === ws);
  const name = workspace?.name;
  const isLead = workspace?.lead === agent;
  const own = useTemplateOf(agent);
  const template = isLead ? null : own;
  const alone = isLead && d.agents.filter((a) => a.workspace === ws).length === 1;
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-3 px-4 text-center">
      <Mark who={agent} state={helper && activityOf(helper)} />
      {template ? (
        <OpeningAgent agent={agent} template={template} />
      ) : (
        <>
          <h2 className="text-lg font-medium text-fg">{name ? `What should ${name} work on?` : 'What should we work on?'}</h2>
          {alone && ws ? <BuildTeam workspace={ws} lead={agent} /> : <ContinueChat agent={agent} />}
        </>
      )}
    </div>
  );
}
