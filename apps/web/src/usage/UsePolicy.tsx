// Settings > Accounts: how far extra agents (subagents, seats) may run an account's week, the daemon's usage_policy.
import { useSetOne } from '#src/settings/data/setOne.ts';
import { useSettings } from '@handline/app-data';

type Policy = 'pace' | 'fast';

const CHOICES: { value: Policy; name: string; detail: string; line: string }[] = [
  { value: 'pace', name: 'On pace', detail: 'Extra agents while there is room', line: 'M2 30 L46 6' },
  { value: 'fast', name: 'Fast', detail: 'Extra agents until the limit', line: 'M2 30 L26 6 L46 6' },
];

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
  const settings = useSettings();
  const save = useSetOne();
  const value: Policy = (settings.data?.values as Record<string, unknown> | undefined)?.usage_policy === 'fast' ? 'fast' : 'pace';
  return (
    <section className="@container">
      <div className="flex flex-col gap-3 px-4 py-3 @xl:flex-row @xl:items-center @xl:justify-between @xl:gap-6">
        <h3 className="text-sm text-fg">Use accounts</h3>
        <div role="radiogroup" aria-label="Use accounts" className="flex flex-col gap-2 @xl:flex-row">
          {CHOICES.map((c) => {
            const on = value === c.value;
            return (
              <button
                key={c.value}
                type="button"
                role="radio"
                aria-checked={on}
                disabled={!settings.isSuccess || save.isPending}
                onClick={() => save.set('usage_policy', c.value)}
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
