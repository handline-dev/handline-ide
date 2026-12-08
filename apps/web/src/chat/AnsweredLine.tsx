// A question the agent asked, once answered: one quiet line where it was asked, its words and the answer.
import type { TranscriptItem } from '@handline/client';
import { MessageCircleQuestion } from 'lucide-react';
import { questionText } from '#src/chat/PromptCard.tsx';
import { clock } from '#src/format/time.ts';
import { Ago } from '#src/ui/Ago.tsx';

export function AnsweredLine({ i }: { i: TranscriptItem }) {
  const a = i.answer;
  const answer = a && 'label' in a ? `You chose ${a.label}` : 'Answered in the terminal';
  const question = i.prompt ? questionText(i.prompt) : null;
  return (
    <div className="flex min-w-0 items-baseline gap-2 pb-3 text-xs text-muted">
      <MessageCircleQuestion size={14} aria-hidden className="shrink-0 self-center" />
      {question && (
        <span className="min-w-0 truncate text-fg" title={question}>
          {question}
        </span>
      )}
      <span className="shrink-0">· {answer}</span>
      <time dateTime={i.at} title={clock(i.at)} className="shrink-0">
        <Ago at={i.at} />
      </time>
    </div>
  );
}
