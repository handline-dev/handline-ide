import { useDirectory } from '@handline/app-data';
import { ContinueChat } from '#src/chat/ContinueChat.tsx';
import { Mark } from '#src/ui/Face.tsx';

/** A chat with nothing said yet: the agent's face and one question, centred above the box. */
export function Opening({ agent }: { agent: string }) {
  const d = useDirectory();
  const ws = d.agents.find((a) => a.key === agent)?.workspace;
  const name = d.workspaces.find((w) => w.key === ws)?.name;
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-3 px-4 text-center">
      <Mark who={agent} />
      <h2 className="text-lg font-medium text-fg">{name ? `What should ${name} work on?` : 'What should we work on?'}</h2>
      <ContinueChat agent={agent} />
    </div>
  );
}
