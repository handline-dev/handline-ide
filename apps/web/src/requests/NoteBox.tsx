import { useRef, type ReactNode } from 'react';
import { useFitHeight } from '#src/ui/useFitHeight.ts';

/** The bar at the foot of a request: the box where a task has its comment box, for words the answer takes along, and the answers to its
 *  right. The box sends nothing itself, so Enter makes a new line. `write` absent: no box (a note already came with the request). */
export function NoteBox({
  words,
  write,
  off,
  answers,
}: {
  words: string;
  write?: (v: string) => void;
  /** An answer is on its way. */ off: boolean;
  answers?: ReactNode;
}) {
  const box = useRef<HTMLTextAreaElement>(null);
  useFitHeight(box, words);
  return (
    <div className="flex shrink-0 items-end gap-2 border-t border-border px-4 py-3">
      {write ? (
        <div className="flex min-w-0 flex-1 rounded-lg border border-border bg-bg px-3 py-0.5 focus-within:border-accent">
          <textarea
            ref={box}
            value={words}
            onChange={(e) => write(e.target.value)}
            readOnly={off}
            rows={1}
            aria-label="Add a note"
            placeholder="Add a note"
            className="scrollbar-auto max-h-60 min-h-6 flex-1 resize-none bg-transparent text-base text-fg outline-none placeholder:text-muted"
          />
        </div>
      ) : (
        <div className="flex-1" />
      )}
      {answers && <div className="flex shrink-0 items-center gap-2">{answers}</div>}
    </div>
  );
}
