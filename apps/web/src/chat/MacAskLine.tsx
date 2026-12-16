// macOS permission windows an agent's command raised, as one quiet line in its chat: macOS alone answers them.
import { useAgentDetail } from '@handline/app-data';
import type { MacAsk, TranscriptItem } from '@handline/client';
import { AnimatePresence, motion } from 'framer-motion';
import { AppWindowMac } from 'lucide-react';
import { clockTime } from '@handline/app-core/shared';
import { macAskNames, useAnswerWhere } from '#src/chat/macAsk.ts';
import { spring } from '#src/motion.ts';
import { Ago } from '#src/ui/Ago.tsx';

/** At the end of the agent's chat while one of its command's windows is up; it folds away once none is. */
export function MacAskLine({ agent }: { agent: string }) {
  const ask = useAgentDetail(agent).data?.macos_ask;
  return (
    <AnimatePresence initial={false}>
      {ask && (
        <motion.div
          key={ask.id}
          initial={{ height: 0, opacity: 0 }}
          animate={{ height: 'auto', opacity: 1 }}
          exit={{ height: 0, opacity: 0 }}
          transition={spring}
          className="overflow-hidden"
        >
          <Waiting m={ask} />
        </motion.div>
      )}
    </AnimatePresence>
  );
}

function Waiting({ m }: { m: MacAsk }) {
  const where = useAnswerWhere(m);
  return <Line name={macAskNames(m)} state={where} at={m.since} />;
}

// @sort-keys
const STATE: Record<NonNullable<TranscriptItem['macos_answered']>['state'], string> = {
  allowed: 'Allowed',
  answered: 'Answered',
  denied: 'Denied',
};

/** What stays in the chat for each window once it is answered. */
export function MacAnsweredLine({ at, answered }: { at: string; answered: NonNullable<TranscriptItem['macos_answered']> }) {
  return <Line name={answered.name} state={STATE[answered.state]} at={at} />;
}

function Line({ name, state, at }: { name: string; state: string; at: string }) {
  return (
    <div className="flex min-w-0 items-baseline gap-2 pb-3 text-xs text-muted">
      <AppWindowMac size={14} aria-hidden className="shrink-0 self-center" />
      <span className="min-w-0 truncate text-fg">{name}</span>
      <span className="shrink-0">· {state}</span>
      <time dateTime={at} title={clockTime(at)} className="shrink-0">
        <Ago at={at} />
      </time>
    </div>
  );
}
