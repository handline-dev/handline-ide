// Settings > Onboarding: the Get started items, done or not by what is true on this machine, Show in sidebar once hidden, and Bring your
// setup while there is something to bring.
import { Check, Download, Eye } from 'lucide-react';
import { openOnboarding, showChecklist, useOnboarding } from '#src/onboarding/data/progress.ts';
import type { ItemId } from '#src/onboarding/data/steps.ts';
import { Block } from '#src/settings/Meter.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { closeSettings, type Section } from '#src/settings/open.ts';
import { Button } from '#src/ui/Button.tsx';

const TITLE: Record<ItemId, string> = {
  folder: 'Pick a chat or folder',
  ai: 'Connect an AI tool',
  github: 'Connect GitHub',
  look: 'Your name and look',
};
const PAGE: Partial<Record<ItemId, Section>> = { ai: 'accounts', github: 'accounts' };

export function OnboardingTab({ go }: { go: (s: Section) => void }) {
  const o = useOnboarding();
  const bring = () => {
    closeSettings();
    openOnboarding();
  };
  return (
    <SettingsPage keep="settings-onboarding" title="Onboarding">
      <Block title={o.allDone ? 'All set' : `${o.doneCount} of ${o.total} done`}>
        <ol className="flex flex-col">
          {o.items.map(({ id, done }) => (
            <li key={id} data-step={id} className="flex items-center gap-3 border-t border-border py-2.5 first:border-t-0">
              <span
                className={`flex size-5 shrink-0 items-center justify-center rounded-full text-xs ${done ? 'bg-success text-bg' : 'border border-border'}`}
              >
                {done ? <Check size={12} role="img" aria-label="Done" /> : <span className="sr-only">Not done</span>}
              </span>
              <span className={`min-w-0 flex-1 text-sm ${done ? 'text-muted line-through' : 'text-fg'}`}>{TITLE[id]}</span>
              {!done && PAGE[id] && (
                <button type="button" className="shrink-0 text-xs text-accent hover:underline" onClick={() => go(PAGE[id]!)}>
                  Open
                </button>
              )}
            </li>
          ))}
        </ol>
      </Block>
      <div className="flex flex-wrap items-center gap-3">
        {o.hidden && !o.allDone && (
          <Button variant="primary" icon={<Eye />} onClick={showChecklist}>
            Show in sidebar
          </Button>
        )}
        {o.bringShown && (
          <Button icon={<Download />} onClick={bring}>
            Import from Claude Code / Codex
          </Button>
        )}
      </div>
    </SettingsPage>
  );
}
