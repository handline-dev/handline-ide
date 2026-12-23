// What an agent runs on, one line of its sidebar hover card: its tool's mark and model, its effort, and its account.
import { effortLabel, listedModel, modelWord, toolOfModel } from '@handline/app-core/shared';
import { useAgentOptions } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { KeyRound } from 'lucide-react';
import { useAccountLabel } from '#src/usage/AccountName.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';

export function RunsLine({ agent }: { agent: AgentView }) {
  const models = useAgentOptions(agent.key).data?.tool_models ?? [];
  const accountLabel = useAccountLabel();
  if (!agent.model && !agent.account) return null;
  const words = [agent.model && modelWord(agent.model, listedModel(models, agent.model)), agent.effort && effortLabel(agent.effort)]
    .filter(Boolean)
    .join(' · ');
  return (
    <div className="flex items-center gap-3 px-1 py-0.5 text-xs text-muted">
      {agent.model && (
        <span className="flex items-center gap-1.5">
          <ToolLogo tool={toolOfModel(models, agent.model)} size={12} brand />
          {words}
        </span>
      )}
      {agent.account && (
        <span className="flex items-center gap-1">
          <KeyRound size={12} />
          {accountLabel(agent.account)}
        </span>
      )}
    </div>
  );
}
