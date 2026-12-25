/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > Accounts: how far extra agents (subagents, seats) may run an account's week, the daemon's usage_policy.
import { useWrite } from '@handline/app-data';
import { Gauge } from 'lucide-react';
import { Section } from '#src/settings/RegistryRow.tsx';
import { choicesOf, useSettingItem } from '#src/settings/data/settingItem.ts';
import { Setting } from '#src/settings/Meter.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';

/** Each choice's picture and words, by the value settings.list gives; the choices themselves and their order come from the list. */
const LOOK: Record<string, { name: string; detail: string; line: string }> = {
  pace: { name: 'On pace', detail: 'Extra agents while there is room', line: 'M2 30 L46 6' },
  fast: { name: 'Fast', detail: 'Extra agents until the limit', line: 'M2 30 L26 6 L46 6' },
};

/** A week's use against its limit, the dotted line at the top. */
function Graph({ line, on }: { line: string; on: boolean }) {
  return (
    <svg width="48" height="32" viewBox="0 0 48 32" className="shrink-0" aria-hidden>
      <path d="M2 6 H46" className="stroke-muted" strokeWidth="1" strokeDasharray="2 2" fill="none" />
      <path d="M2 30 H46" className="stroke-border" strokeWidth="1" fill="none" />
      <path d={line} className={on ? 'stroke-accent' : 'stroke-muted'} strokeWidth="2" fill="none" strokeLinejoin="round" />
    </svg>
  );
}

/** Under On pace: how far past an even weekly pace an account may run, in points of the week. */
function RunAhead() {
  const { item, value: raw, ready } = useSettingItem('pace_ahead_pts');
  const save = useWrite('setting.set');
  const value = typeof raw === 'string' ? raw : null;
  if (!item || !value) return null;
  return (
    <div className="border-t border-border">
      <Setting title="Run ahead of the week" note={`Up to ${value}% past an even pace, so a day off is not lost`}>
        <Segmented
          label={item.label}
          value={value}
          options={choicesOf(item)}
          word={(c) => `${c}%`}
          disabled={!ready || save.isPending}
          onChange={(c) => save.mutate({ key: 'pace_ahead_pts', value: c })}
        />
      </Setting>
    </div>
  );
}

export function UsePolicy() {
  const { item, value, ready } = useSettingItem('usage_policy');
  const save = useWrite('setting.set');
  const label = item?.label ?? '';
  return (
    <Section title="Use accounts" icon={<Gauge size={16} />} about="How fast agents spend your AI plans">
      <div className="@container p-3">
        <div role="radiogroup" aria-label={label} className="flex flex-col gap-2 @xl:flex-row">
          {choicesOf(item).map((choice) => {
            const c = { value: choice, ...(LOOK[choice] ?? { name: choice, detail: '', line: '' }) };
            const on = value === c.value;
            return (
              <button
                key={c.value}
                type="button"
                role="radio"
                aria-checked={on}
                disabled={!ready || save.isPending}
                onClick={() => save.mutate({ key: 'usage_policy', value: c.value })}
                className={`flex items-center gap-3 rounded-md px-3 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent @xl:flex-1 ${on ? 'border-2 border-accent bg-selected' : 'border border-border m-px hover:bg-hover/30'}`}
              >
                <Graph line={c.line} on={on} />
                <span className="flex min-w-0 flex-col">
                  <span className="text-sm text-fg">{c.name}</span>
                  <span className="text-xs text-muted">{c.detail}</span>
                </span>
              </button>
            );
          })}
        </div>
      </div>
      {value === 'pace' && <RunAhead />}
    </Section>
  );
}
