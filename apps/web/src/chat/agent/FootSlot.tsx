// The chat foot's one slot, over the message box: the requests that wait on the viewer, or the turn's dots (and what the agent waits on).
// One AnimatePresence, so a sent message turns the panel into the dots where it stood, with no gap above, and back.
import { restartingLine } from '@handline/app-core/shared';
import { useAgents } from '@handline/app-data';
import { AnimatePresence } from 'framer-motion';
import { PinList, useAskPins } from '#src/chat/agent/AskPins.tsx';
import { MoveSteps, useSwitchLock } from '#src/chat/agent/AccountSwitch.tsx';
import { COMPACTING_WORDS, useCompacting } from '#src/chat/agent/compaction.ts';
import { FootRow, useHoldLine } from '#src/chat/agent/HoldBar.tsx';
import { restarting } from '#src/layout/agentList.ts';
import { Grow } from '#src/ui/Grow.tsx';

export function FootSlot({ agent, turnRunning }: { agent: string; turnRunning: boolean }) {
  const pins = useAskPins(agent);
  const view = useAgents().data?.agents.find((a) => a.key === agent);
  // A compaction, a move or a restart under way takes the turn's row.
  const compacting = useCompacting(agent);
  const switching = useSwitchLock(agent);
  const restart =
    (compacting ? COMPACTING_WORDS[compacting] : switching) ?? (view?.handoff && restarting(view) ? restartingLine(view.handoff) : null);
  const hold = useHoldLine(agent);
  // A move kept for the turn's end, or a turn held off, has its own card in the stream's foot.
  const shown = !view?.pending_move && !(view?.held_on != null && view.held_on.silent_since !== null);
  return (
    <AnimatePresence mode="sync" initial={false}>
      {pins.length > 0 ? (
        <Grow key="pins">
          <PinList pins={pins} />
        </Grow>
      ) : (
        shown && (
          <Grow key="foot">
            <FootRow
              busy={!!restart || turnRunning}
              hold={hold}
              restart={restart}
              move={!compacting && switching ? <MoveSteps agent={agent} /> : undefined}
            />
          </Grow>
        )
      )}
    </AnimatePresence>
  );
}
