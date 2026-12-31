// The one look for what stops or holds work: its mark, its words and what gets past it, in the chat and on a task's page.
import type { ReactNode } from 'react';

const TONE = {
  stop: 'border-danger/30 bg-danger/10',
  wait: 'border-warning/30 bg-warning/10',
  busy: 'border-border',
} as const;

export function Bar({
  tone,
  mark,
  children,
  buttons,
}: {
  tone: keyof typeof TONE;
  mark: ReactNode;
  children: ReactNode;
  buttons?: ReactNode;
}) {
  return (
    <div role="status" className={`flex min-w-0 items-center gap-3 rounded-lg border px-3 py-2 text-sm ${TONE[tone]}`}>
      <span className="grid size-4 shrink-0 place-items-center">{mark}</span>
      {children}
      {buttons && <span className="flex shrink-0 items-center gap-2">{buttons}</span>}
    </div>
  );
}

/** The reason wraps under the subject when both do not fit; its dot then falls outside the box and is clipped. */
export function BarWords({ subject, reason }: { subject: string; reason: string | null }) {
  return (
    <span className="flex min-w-0 flex-1 flex-wrap gap-x-3 overflow-hidden">
      <span className="max-w-full truncate" title={subject}>
        {subject}
      </span>
      {reason && (
        <span className="relative max-w-full text-muted">
          <span aria-hidden className="absolute -left-2">
            ·
          </span>
          <span className="block truncate" title={reason}>
            {reason}
          </span>
        </span>
      )}
    </span>
  );
}
