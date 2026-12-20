import { useAgentDetail, useChatActions, useNameOf } from '@handline/app-data';
import { clockTime } from '@handline/app-core/shared';
import { ArrowUp, X } from 'lucide-react';
import { Ago } from '#src/ui/Ago.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { Ticks } from '#src/chat/Ticks.tsx';

/** What a held message waits for: an open Allow or Deny, else the agent's turn. */
function useWaitsFor(agent: string): string {
  const prompt = useAgentDetail(agent).data?.prompt;
  const nameOf = useNameOf();
  return prompt?.kind === 'permission' ? 'Waits for Allow or Deny' : `Waits for ${nameOf(agent)}'s turn`;
}

/** Under a message of mine the agent does not have yet: its one tick, always shown at the bubble's edge, what it waits for as the
 * tick's tooltip; on hover its time, Send now and Cancel beside it. `left`: the bubble is on the left (a ! command), so the tick is too. */
export function HeldLine({ agent, id, at, left }: { agent: string; id: number; at: string; left: boolean }) {
  const { sendNow, cancel } = useChatActions(agent);
  const why = useWaitsFor(agent);
  return (
    <div className="flex h-6 items-center gap-1.5 text-xs text-muted">
      <span className="flex items-center gap-1.5 opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
        <time dateTime={at} title={clockTime(at)}>
          <Ago at={at} />
        </time>
        <IconButton className="size-6!" label="Send now" onClick={() => sendNow(id)}>
          <ArrowUp size={14} />
        </IconButton>
        <IconButton
          className="size-6!"
          label="Cancel"
          onClick={() => void cancel(id).catch((e: unknown) => toastFailed("Couldn't cancel", e))}
        >
          <X size={14} />
        </IconButton>
      </span>
      <span className={`flex ${left ? 'order-first' : ''}`}>
        <Ticks level={1} title={why} />
      </span>
    </div>
  );
}
