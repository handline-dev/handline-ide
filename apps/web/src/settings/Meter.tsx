import type { ReactNode } from 'react';

/** A settings section: its icon and title above a white card (with `action` beside the title and an optional muted line under it), its
 *  rows split by thin lines. */
export function Block({
  title,
  icon,
  action,
  note,
  children,
}: {
  title: string;
  icon?: ReactNode;
  action?: ReactNode;
  note?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="flex flex-col gap-2">
      <div className="flex flex-col gap-0.5 px-1">
        <h2 className="flex items-center gap-2 text-base font-semibold text-fg">
          {icon && <span className="text-muted">{icon}</span>}
          {title}
          {action}
        </h2>
        {note && <p className="text-sm text-muted">{note}</p>}
      </div>
      <div className="flex flex-col divide-y divide-border rounded-xl border border-border bg-bg">{children}</div>
    </section>
  );
}

/** One setting: what it is and what it does at the left, its control at the right (under it when narrow), and `below` across the full width. */
export function Setting({ title, note, below, children }: { title: ReactNode; note?: ReactNode; below?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex min-h-11 flex-wrap items-center justify-between gap-x-4 gap-y-2 px-4 py-2.5">
      <div className="min-w-0 flex-1 basis-56">
        <div className="text-sm text-fg">{title}</div>
        {note && <p className="text-xs text-muted">{note}</p>}
      </div>
      {children}
      {below && <div className="flex basis-full flex-col gap-1">{below}</div>}
    </div>
  );
}
