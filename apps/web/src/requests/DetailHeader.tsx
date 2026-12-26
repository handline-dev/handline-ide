// The head of every request's detail: its kind icon, the title, who asks and when, and how it ended at the right.
import type { ReactNode } from 'react';
import { agoOrDate } from '@handline/app-core/shared';
import { Name } from '#src/ui/Face.tsx';

export function DetailHeader({
  icon,
  title,
  tags,
  actions,
  asker,
  at,
  end,
}: {
  icon: ReactNode;
  title: ReactNode;
  tags?: ReactNode;
  /** The answers, on the title line at the right. */
  actions?: ReactNode;
  asker?: string | null;
  at: string;
  end?: ReactNode;
}) {
  return (
    <div className="flex items-start gap-3">
      <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-warning-text/10">{icon}</span>
      <div className="min-w-0 flex-1">
        <h1 className="flex flex-wrap items-center gap-2 text-lg leading-8 font-semibold text-fg">
          {title}
          {tags}
        </h1>
        <p className="text-xs text-muted">
          {asker && (
            <>
              <Name who={asker} /> asks ·{' '}
            </>
          )}
          {agoOrDate(at)}
        </p>
      </div>
      {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
      {end}
    </div>
  );
}
