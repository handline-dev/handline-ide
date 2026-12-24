// A permission the agent asked for, once answered: one quiet line where it was asked, like an answered question. An app capture shows
// the app's icon and what it was allowed to do; a command shows a shield and the command in mono.
import { useWrite } from '@handline/app-data';
import type { TranscriptItem } from '@handline/client';
import { ShieldCheck } from 'lucide-react';
import { clockTime } from '@handline/app-core/shared';
import { AppIcon } from '#src/ui/AppIcon.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

const ANSWER: Record<string, string> = {
  Allowed: 'Allowed once',
  'Allowed always': 'Allowed always',
  Denied: 'Denied',
  Withdrawn: 'No answer', // the daemon closes a withdrawn and a timed-out ask the same way
};

/** The answer in words: how it went, and the device it was given on when that was not this one. */
export const answerWords = (a: NonNullable<TranscriptItem['answer']>): string => {
  const word = ANSWER[a.label] ?? a.label;
  return a.by ? `${word} on ${a.by}` : word;
};

export function AnsweredPermission({ i }: { i: TranscriptItem }) {
  const remove = useWrite('screen.always_remove');
  const { prompt, answer } = i;
  if (!prompt || !answer) return null;
  const bundle = prompt.app?.bundle;
  const what = prompt.command ?? prompt.tool ?? '';
  const stopped = remove.isSuccess;
  return (
    <div className="group flex min-w-0 items-baseline gap-2 pb-3 text-xs text-muted">
      <span className="shrink-0 self-center">{bundle ? <AppIcon bundle={bundle} size={14} /> : <ShieldCheck size={14} aria-hidden />}</span>
      <span className={`min-w-0 truncate text-fg ${bundle ? '' : 'font-mono'}`} title={what}>
        {what}
      </span>
      <span className="shrink-0">· {answerWords(answer)}</span>
      <time dateTime={i.at} title={clockTime(i.at)} className="shrink-0">
        <Ago at={i.at} />
      </time>
      {answer.label === 'Allowed always' &&
        bundle &&
        (stopped ? (
          <span className="shrink-0">· stopped</span>
        ) : (
          <button
            type="button"
            disabled={remove.isPending}
            onClick={() => remove.mutate({ bundle })}
            className="flex shrink-0 items-center gap-1 text-accent opacity-0 group-hover:opacity-100 focus-visible:opacity-100 [@media(hover:none)]:opacity-100"
          >
            {remove.isPending && <Spinner size={10} />}
            Stop allowing
          </button>
        ))}
    </div>
  );
}
