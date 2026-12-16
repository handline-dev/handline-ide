// A question the agent asked, once answered: one quiet line where it was asked, its words and the answer.
import type { TranscriptItem } from '@handline/client';
import { MessageCircleQuestion } from 'lucide-react';
import { questionText } from '@handline/app-core/shared';
import { clockTime } from '@handline/app-core/shared';
import { Ago } from '#src/ui/Ago.tsx';

// A row closed before the daemon wrote how prompts end has no answer: where it was answered is not known.
export function answerText(a: TranscriptItem['answer']): string {
  if (!a) return 'Answered';
  if (a.label === 'Answered' && a.note) return `You answered ${a.note}`;
  return a.label;
}

export function AnsweredLine({ i }: { i: TranscriptItem }) {
  const answer = answerText(i.answer);
  const question = i.prompt ? questionText(i.prompt) : null;
  return (
    <div className="flex min-w-0 items-baseline gap-2 pb-3 text-xs text-muted">
      <MessageCircleQuestion size={14} aria-hidden className="shrink-0 self-center" />
      {question && (
        <span className="min-w-0 truncate text-fg" title={question}>
          {question}
        </span>
      )}
      <span className="max-w-1/2 shrink-0 truncate" title={answer}>
        · {answer}
      </span>
      <time dateTime={i.at} title={clockTime(i.at)} className="shrink-0">
        <Ago at={i.at} />
      </time>
    </div>
  );
}
