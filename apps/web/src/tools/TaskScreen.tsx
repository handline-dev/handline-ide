// The browser the task's agent holds, above the task's comment box: the agent chat's own row, with the login need when the agent waits for one.
import { useAgents } from '@handline/app-data';
import { ScreenRow } from '#src/chat/agent/ScreenRow.tsx';
import { Page } from '#src/ui/Page.tsx';

export function TaskScreen({ agent }: { agent: string | undefined }) {
  const screens = useAgents().data?.agents.find((a) => a.key === agent)?.screens;
  const held = screens?.find((s) => s.source === 'browser' && !s.stopped);
  if (!agent || !held) return null;
  return (
    <Page>
      <div className="py-2">
        <ScreenRow agent={agent} screen={held} />
      </div>
    </Page>
  );
}
