// Settings > Accounts: how far extra agents (subagents, seats) may run an account's week, the daemon's usage_policy.
import { useWrite } from '@handline/app-data';
import { choicesOf, useSettingItem } from '#src/settings/data/settingItem.ts';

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

export function UsePolicy() {
  const { item, value, ready } = useSettingItem('usage_policy');
  const save = useWrite('setting.set');
  const label = item?.label ?? '';
  return (
    <section className="@container">
      <div className="flex flex-col gap-3 py-3 @xl:flex-row @xl:items-center @xl:justify-between @xl:gap-6">
        <h3 className="w-52 shrink-0 text-sm text-fg">{label}</h3>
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
                className={`flex items-center gap-3 rounded-md px-3 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent @xl:w-60 ${on ? 'border-2 border-accent bg-selected' : 'border border-border m-px hover:bg-hover/30'}`}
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
    </section>
  );
}
