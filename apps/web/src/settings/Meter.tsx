import type { ReactNode } from 'react';

/** A settings section: a small muted title (with `action` beside it), an optional muted line, then its rows divided by lines. */
export function Block({ title, action, note, children }: { title: string; action?: ReactNode; note?: ReactNode; children: ReactNode }) {
  return (
    <section className="flex flex-col">
      <h2 className="flex items-center gap-2 pb-1 text-xs font-medium text-muted">
        {title}
        {action}
      </h2>
      {note && <p className="pb-1 text-xs text-muted">{note}</p>}
      {children}
    </section>
  );
}

/** One setting: what it is and what it does at the left, its control at the right (under it when narrow), and `below` across the full width. */
export function Setting({ title, note, below, children }: { title: ReactNode; note?: ReactNode; below?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex min-h-11 flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b border-border py-1.5">
      <div className="min-w-0 flex-1 basis-56">
        <div className="text-sm text-fg">{title}</div>
        {note && <p className="text-xs text-muted">{note}</p>}
      </div>
      {children}
      {below && <div className="flex basis-full flex-col gap-1">{below}</div>}
    </div>
  );
}
