// Sends several agents to other devices, one move each, as one batch: its failures are told in one toast.
import type { Methods } from '@handline/client';
import { beginAgentMoveBatch, finishAgentMove, settleAgentSend, trackAgentMove } from '#src/settings/data/agentMoveBatches.ts';
import { failureOf } from '#src/ui/toastFailed.ts';

type Target = { agent: string; name: string; from: string; to: string };
type Move = { agent: string; from: string; to: string };

/** `watch`: false where nothing moves, so there is no batch to follow. */
export function sendAgentMoves(o: {
  daemon: string;
  targets: readonly Target[];
  send: (move: Move) => Promise<Methods['agent.device.move']['result']>;
  watch: boolean;
}) {
  const batch = o.watch ? beginAgentMoveBatch(o.daemon, o.targets.length) : null;
  return Promise.allSettled(
    o.targets.map(async ({ agent, name, from, to }) => {
      try {
        const result = await o.send({ agent, from, to });
        if (batch !== null) {
          if (result.action.state === 'running') trackAgentMove(batch, agent, { name, id: result.action.id });
          else if (result.action.state === 'failed') finishAgentMove(batch, agent, { name, reason: result.action.said });
        }
        return result;
      } catch (error) {
        if (batch !== null) finishAgentMove(batch, agent, { name, reason: failureOf(error).line });
        throw error;
      } finally {
        if (batch !== null) settleAgentSend(batch);
      }
    }),
  );
}
