// A question the agent asked, once answered: one quiet line where it was asked, and the choice picked as the person's bubble.
import type { TranscriptItem } from '@handline/client';
import { MessageCircleQuestion } from 'lucide-react';
import { clockTime, promptHead } from '@handline/app-core/shared';
import { Ago } from '#src/ui/Ago.tsx';
import { createContext, useContext } from 'react';
import { motion } from 'framer-motion';
import { spring } from '#src/motion.ts';

// A row closed before the daemon wrote how prompts end has no answer: where it was answered is not known.
export function answerText(a: TranscriptItem['answer']): string {
  if (!a) return 'Answered';
  if (a.label === 'Answered' && a.note) return `You answered ${a.note}`;
  return a.label;
}

/** The prompt items a message of the person's answered (ChatMessage.answers): their words show once, as that message. */
export const TypedAnswers = createContext<ReadonlySet<number>>(new Set());

/** A choice picked on the card is said as the person's bubble under the settled question; words typed in the box are their own message,
 * so the line says no answer then. A choice that just came in rises in; one from history just shows. */
export function AnsweredLine({ i, arrived = false }: { i: TranscriptItem; arrived?: boolean }) {
  const typed = useContext(TypedAnswers).has(i.id);
  const picked = !typed && i.answer?.label === 'Answered' && i.answer.note ? i.answer.note : null;
  const answer = typed || picked ? null : answerText(i.answer);
  const question = i.prompt ? promptHead(i.prompt).question : null;
  return (
    <div className="flex flex-col pb-3">
      <div className="flex min-w-0 items-baseline gap-2 text-xs text-muted">
        <MessageCircleQuestion size={14} aria-hidden className="shrink-0 self-center" />
        {question && (
          <span className="min-w-0 truncate" title={question}>
            {question}
          </span>
        )}
        {answer && (
          <span className="max-w-1/2 shrink-0 truncate" title={answer}>
            · {answer}
          </span>
        )}
        <time dateTime={i.at} title={clockTime(i.at)} className="shrink-0">
          <Ago at={i.at} />
        </time>
      </div>
      {picked && (
        <motion.div
          initial={arrived ? { opacity: 0, y: 8 } : false}
          animate={{ opacity: 1, y: 0 }}
          transition={spring}
          className="mt-3 max-w-150 self-end rounded-xl bg-selected px-4 py-2 text-base text-fg"
        >
          {picked}
        </motion.div>
      )}
    </div>
  );
}
