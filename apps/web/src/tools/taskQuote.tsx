import { createContext, useContext, useState, type ReactNode } from 'react';
import { Quotable } from '#src/ui/Quotable.tsx';

/** The draft with a passage added as a Markdown quote, a blank line before it and after it, so the next words go under it. */
export const withQuote = (draft: string, passage: string) => {
  const kept = draft.trimEnd();
  const quote = passage
    .trim()
    .split('\n')
    .map((l) => `> ${l}`.trimEnd())
    .join('\n');
  return `${kept ? `${kept}\n\n` : ''}${quote}\n\n`;
};

/** Where a passage selected on a task goes: its comment box. None outside a task with a box. */
export const QuoteTo = createContext<((passage: string) => void) | null>(null);

/** Text on a task that offers Quote on a selection, into the task's comment box. */
export function TaskQuotable({ on = true, children }: { on?: boolean; children: ReactNode }) {
  const quote = useContext(QuoteTo);
  if (!quote) return children;
  return (
    <Quotable on={on} onQuote={quote}>
      {children}
    </Quotable>
  );
}

/** Quote into a task's draft; `quoted` counts the quotes, for the box to take the keys after each. */
export function useTaskQuote(setDraft: (next: (d: string) => string) => void) {
  const [quoted, setQuoted] = useState(0);
  const quote = (passage: string) => {
    setDraft((d) => withQuote(d, passage));
    setQuoted((n) => n + 1);
  };
  return { quote, quoted };
}
