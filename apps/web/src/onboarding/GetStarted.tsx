// The sidebar's foot after the first run: Get started, how many of its items are done, Hide, a thin bar and the items, each done by what
// is true on the machine. Hidden, Settings > Onboarding brings it back.
import { Check, Circle } from 'lucide-react';
import type { ReactNode } from 'react';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import type { ItemId } from '#src/onboarding/data/steps.ts';
import { setAppMode } from '#src/layout/appMode.ts';
import { openSettings } from '#src/settings/open.ts';
import { Appearing } from '#src/ui/Grow.tsx';
import { openConnectTool } from '#src/usage/ConnectTool.tsx';
import { AI_VENDORS } from '#src/onboarding/data/steps.ts';
import { editLook, useLook, useSetLook } from '#src/town/mode.tsx';

const LABEL: Record<ItemId, string> = {
  folder: 'Pick a chat or folder',
  ai: 'Connect an AI tool',
  github: 'Connect GitHub',
  mac: 'Mac permissions',
  look: 'Your name and look',
};

export function GetStarted() {
  const ob = useOnboarding();
  const look = useLook();
  const save = useSetLook();
  // The folder is picked in the IDE's main pane, so from Town it switches there; the others open where they are done.
  const press: Record<ItemId, (() => void) | undefined> = {
    folder: () => setAppMode('ide'),
    ai: () => void openConnectTool({ vendor: AI_VENDORS[0], accounts: [] }),
    github: () => openSettings({ section: 'account' }),
    mac: () => openSettings({ section: 'permissions' }),
    look: () => void editLook({ title: 'Your name and look', look, founder: true, save }),
  };
  return (
    <Appearing gap={4} className="-mx-2 shrink-0">
      {ob.shown && (
        <section aria-label="Get started" className="flex shrink-0 flex-col gap-2 border-t border-border px-4 pt-3">
          <div className="flex items-baseline gap-2 text-xs">
            <span className="flex-1 font-semibold text-fg">Get started</span>
            <span className="text-muted tabular-nums">
              {ob.doneCount} of {ob.total} ·{' '}
              <button type="button" onClick={ob.hide} className="hover:text-fg">
                Hide
              </button>
            </span>
          </div>
          <span
            role="progressbar"
            aria-valuemin={0}
            aria-valuemax={ob.total}
            aria-valuenow={ob.doneCount}
            className="block h-1 overflow-hidden rounded-full bg-border"
          >
            <span className="block h-full bg-accent" style={{ width: `${(ob.doneCount / ob.total) * 100}%` }} />
          </span>
          <ul className="flex flex-col pb-1">
            {ob.items.map((i) => (
              <Item key={i.id} done={i.done} onPress={i.done ? undefined : press[i.id]}>
                {LABEL[i.id]}
              </Item>
            ))}
          </ul>
        </section>
      )}
    </Appearing>
  );
}

function Item({ done, onPress, children }: { done: boolean; onPress?: () => void; children: ReactNode }) {
  const mark = done ? (
    <span className="grid size-3.5 shrink-0 place-items-center rounded-full bg-success text-bg">
      <Check size={10} strokeWidth={3} role="img" aria-label="Done" />
    </span>
  ) : (
    <Circle size={14} className="shrink-0 text-muted" aria-hidden />
  );
  const words = <span className={`truncate ${done ? 'text-muted line-through' : ''}`}>{children}</span>;
  const line = 'flex h-7 w-full items-center gap-2 text-left text-sm';
  return (
    <li>
      {onPress ? (
        <button type="button" onClick={onPress} className={`${line} hover:text-fg`}>
          {mark}
          {words}
        </button>
      ) : (
        <span className={line}>
          {mark}
          {words}
        </span>
      )}
    </li>
  );
}
