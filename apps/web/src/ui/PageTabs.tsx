// Tabs under a page's title: each an icon and its label, the shown one underlined.
import type { ReactNode } from 'react';

export type PageTab<K extends string> = { key: K; label: string; icon: ReactNode };

export function PageTabs<K extends string>({ tabs, shown, onShow }: { tabs: PageTab<K>[]; shown: K; onShow: (key: K) => void }) {
  return (
    <div role="tablist" className="flex gap-5 border-b border-border">
      {tabs.map((t) => {
        const on = t.key === shown;
        return (
          <button
            key={t.key}
            type="button"
            role="tab"
            data-tab={t.key}
            aria-selected={on}
            onClick={() => onShow(t.key)}
            className={`-mb-px flex items-center gap-1.5 border-b-2 py-2 text-sm outline-none focus-visible:text-fg ${
              on ? 'border-fg text-fg' : 'border-transparent text-muted hover:text-fg'
            }`}
          >
            {t.icon}
            {t.label}
          </button>
        );
      })}
    </div>
  );
}
