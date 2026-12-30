// One frame for every Settings screen: the title at the top, the screen's one main button at the right, then its sections.
import type { ReactNode } from 'react';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

export function SettingsPage({
  keep,
  bar,
  title,
  about,
  action,
  room = '',
  top = 'pt-3',
  children,
}: {
  /** Space kept under the last row, for a bar floating over the page (selectionRoom). */
  room?: string;
  /** The space over the first thing on the page. */
  top?: 'pt-3' | 'pt-6';
  keep: string;
  /** A detail page's navigation bar, above all else. */
  bar?: ReactNode;
  /** None on a detail page, whose name the bar carries. */
  title?: ReactNode;
  /** One line under the title saying what the page is. */
  about?: ReactNode;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <ScrollFade keep={keep} className={`min-h-0 flex-1 ${room}`}>
      <div className="mx-auto w-full max-w-180 px-4">
        <div className={`flex flex-col gap-6 pb-8 ${top}`}>
          {bar}
          {(title || about || action) && (
            <div className="flex items-end justify-between gap-4">
              <div className="flex flex-col gap-1">
                {title && <h1 className="font-semibold text-fg">{title}</h1>}
                {about && <p className="text-sm text-muted">{about}</p>}
              </div>
              {action}
            </div>
          )}
          {children}
        </div>
      </div>
    </ScrollFade>
  );
}
