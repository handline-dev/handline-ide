import { useAgentDetail, useChatActions, useNameOf } from '@handline/app-data';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** What a held message waits for: an open Allow or Deny, else the agent's turn. */
function useWaitsFor(agent: string): string {
  const prompt = useAgentDetail(agent).data?.prompt;
  const nameOf = useNameOf();
  return prompt?.kind === 'permission' ? 'Waits for Allow or Deny' : `Waits for ${nameOf(agent)}'s turn`;
}

/** Under a message of mine the agent does not have yet: what it waits for, and Send now or Cancel. */
export function HeldLine({ agent, id }: { agent: string; id: number }) {
  const { sendNow, cancel } = useChatActions(agent);
  const why = useWaitsFor(agent);
  return (
    <div className="mt-1 flex h-6 max-w-150 items-center gap-3 text-xs">
      <span role="note" className="text-warning">
        {why}
      </span>
      <button type="button" className="text-accent hover:underline" onClick={() => sendNow(id)}>
        Send now
      </button>
      <button
        type="button"
        className="text-accent hover:underline"
        onClick={() => void cancel(id).catch((e: unknown) => toastFailed("Couldn't cancel", e))}
      >
        Cancel
      </button>
    </div>
  );
}
