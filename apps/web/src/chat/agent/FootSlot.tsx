// The chat foot's one slot, over the message box: the requests that wait on the viewer, or the turn's dots (and what the agent waits on).
// One AnimatePresence, so a sent message turns the panel into the dots where it stood, with no gap above, and back.
import { footShownOf } from '@handline/app-core/agents';
import { restartingLine, summarizingLine } from '@handline/app-core/shared';
import { switching, useAgents } from '@handline/app-data';
import { AnimatePresence } from 'framer-motion';
import { BarView, useAgentBar } from '#src/chat/agent/AgentBar.tsx';
import { PinList, useAskPins } from '#src/chat/agent/AskPins.tsx';
import { MoveSteps, useSwitchLock } from '#src/chat/agent/AccountSwitch.tsx';
import { COMPACTING_WORDS, useCompacting } from '#src/chat/agent/compaction.ts';
import { FootRow, useHoldLine } from '#src/chat/agent/HoldBar.tsx';
import { restarting } from '#src/layout/agentList.ts';
import { Grow } from '#src/ui/Grow.tsx';

/** One thing at a time stands over the message box: a stop, then the requests that wait on the person, then a wait, then the turn's row. */
export function FootSlot({ agent, turnRunning }: { agent: string; turnRunning: boolean }) {
  const barState = useAgentBar(agent);
  const bar = barState.bar && <BarView agent={agent} state={barState} />;
  const pins = useAskPins(agent);
  const view = useAgents().data?.agents.find((a) => a.key === agent);
  // A compaction, a move or a restart under way takes the turn's row.
  const compacting = useCompacting(agent);
  const moving = useSwitchLock(agent);
  const restart =
    summarizingLine(view?.handoff) ??
    (compacting ? COMPACTING_WORDS[compacting] : moving) ??
    (view?.handoff && restarting(view) && !switching(view) ? restartingLine(view.handoff) : null);
  const hold = useHoldLine(agent);
  // A move kept for the turn's end, or a turn held off, is the bar's now, so its row is not drawn too.
  const shown = !view?.pending_move && !(view?.held_on != null && view.held_on.silent_since !== null);
  const turn = shown && (turnRunning || !!restart || !!hold);
  const one = footShownOf({ bar: barState.bar, pins: pins.length > 0, turn });
  return (
    <AnimatePresence mode="sync" initial={false}>
      {(one === 'stop' || one === 'wait') && bar && <Grow key="bar">{bar}</Grow>}
      {one === 'pins' && (
        <Grow key="pins">
          <PinList pins={pins} />
        </Grow>
      )}
      {one === 'turn' && (
        <Grow key="foot">
          <FootRow
            busy={!!restart || turnRunning}
            hold={hold}
            restart={restart}
            move={!compacting && moving ? <MoveSteps agent={agent} /> : undefined}
          />
        </Grow>
      )}
    </AnimatePresence>
  );
}
