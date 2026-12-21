import { useRef } from 'react';
import { Page } from '#src/ui/Page.tsx';
import { useFitHeight } from '#src/ui/useFitHeight.ts';

/** The box at the foot of a request, where a task has its comment box: words the answer takes along. It sends nothing itself, so Enter
 *  makes a new line. */
export function NoteBox({
  words,
  write,
  off,
}: {
  words: string;
  write: (v: string) => void;
  /** An answer is on its way. */ off: boolean;
}) {
  const box = useRef<HTMLTextAreaElement>(null);
  useFitHeight(box, words);
  return (
    <Page className="shrink-0">
      <div className="my-3 flex rounded-xl border border-border bg-bg py-2 pr-2 pl-4 focus-within:border-accent">
        <textarea
          ref={box}
          value={words}
          onChange={(e) => write(e.target.value)}
          readOnly={off}
          rows={1}
          aria-label="Add a note"
          placeholder="Add a note"
          className="scrollbar-auto max-h-60 min-h-16 flex-1 resize-none bg-transparent py-0.5 pr-2 text-base text-fg outline-none placeholder:text-muted"
        />
      </div>
    </Page>
  );
}
