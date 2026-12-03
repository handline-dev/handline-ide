// What an opened step shows: its output or file change, a thought's text, read whole (chat.step) only once it is opened.
import type { TranscriptItem } from '@handline/client';
import { useStep } from '@handline/app-data';
import { createContext, useContext, useEffect, type ReactNode } from 'react';
import { LinesLoading } from '#src/ui/Loading.tsx';
import { toast } from '#src/ui/toast.tsx';
import { CodeLine, langOf } from '#src/ui/code.tsx';

/** The agent whose steps are drawn, for the read of an opened one. */
export const StepAgent = createContext('');

/** Whether a step has anything to open: a thought's or an output's lines, or a file change. */
export const opens = (i: TranscriptItem) => !!i.lines || i.added != null || i.removed != null;

export function StepBody({ i, kids }: { i: TranscriptItem; kids: ReactNode }) {
  const agent = useContext(StepAgent);
  const q = useStep(agent, i, opens(i));
  const s = q.data;
  const failed = q.isError;
  useEffect(() => {
    if (failed) toast('Could not read this step', { tone: 'warning' });
  }, [failed]);
  const thinking = i.kind === 'thinking';
  return (
    <>
      {q.isLoading && <LinesLoading lines={1} />}
      {thinking && s?.text && <p className="text-muted italic">{s.text}</p>}
      {kids}
      {s?.diff ? (
        <Diff d={s.diff} lang={langOf(i.text ?? '')} />
      ) : (
        !thinking && s?.output && <Output text={s.output} dropped={s.dropped_lines} />
      )}
    </>
  );
}

const block = 'overflow-x-auto rounded-lg bg-surface px-2.5 py-2 font-mono text-xs whitespace-pre';

function Output({ text, dropped }: { text: string; dropped?: number }) {
  return (
    <div>
      <pre className={`${block} text-fg`}>{text}</pre>
      {!!dropped && <p className="mt-1 text-xs text-muted">{dropped} more lines not kept</p>}
    </div>
  );
}

/** An edit's change, line by line: added on green, removed on red, each in its language's colours, the rest as it was. */
function Diff({ d, lang }: { d: NonNullable<TranscriptItem['diff']>; lang: string | undefined }) {
  return (
    <div>
      <pre className={block}>
        {d.hunks.flatMap((h, n) => [
          ...(n > 0
            ? [
                <span key={`gap${n}`} className="block text-muted">
                  ⋯
                </span>,
              ]
            : []),
          ...h.lines.map((l, k) => (
            <span key={`${n}:${k}`} className={`block ${l.startsWith('+') ? 'bg-success/10' : l.startsWith('-') ? 'bg-danger/10' : ''}`}>
              {l.slice(0, 1)}
              <CodeLine text={l.slice(1)} lang={lang} />
            </span>
          )),
        ])}
      </pre>
      {!!d.dropped_lines && <p className="mt-1 text-xs text-muted">{d.dropped_lines} more lines not kept</p>}
    </div>
  );
}
