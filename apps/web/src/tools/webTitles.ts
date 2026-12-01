// Each web tab's live page, from its webview's events: the title the tab bar shows, and the address it was last on, which a restart
// reopens (kept as `tab/<id>/at`, so it goes with the tab). Never written into the tab's `opens`: changing that is a new tab and a reload.
import { useSyncExternalStore } from 'react';
import { read, write } from '#src/persist/kv.ts';
import { listeners } from '#src/persist/store.ts';

export type Live = { title?: string; url?: string };

const key = (tab: string) => `tab/${tab}/at`;
let live: Record<string, Live> = {};
const { emit, subscribe } = listeners();

const hostOf = (url: string | undefined) => {
  try {
    return url ? new URL(url).host : '';
  } catch {
    return '';
  }
};

/** A web tab's label: the page's title, else its live host, else the host it opened on, else "Web". */
export const webLabel = (l: Live | undefined, opens: string | undefined) =>
  l?.title?.trim() || hostOf(l?.url) || hostOf(opens?.startsWith('web:') ? opens.slice(4) : undefined) || 'Web';

export const webTitles = {
  title(tab: string, title: string) {
    live = { ...live, [tab]: { ...live[tab], title } };
    emit();
  },
  /** The page moved to `url`: a new page has no title until it says one. */
  at(tab: string, url: string, main = true) {
    if (!/^https?:/.test(url)) return;
    live = { ...live, [tab]: main ? { url } : { ...live[tab], url } };
    write(key(tab), url);
    emit();
  },
  /** The pages of `tabs` are gone. */
  forget(tabs: readonly string[]) {
    if (!tabs.some((t) => t in live)) return;
    live = { ...live };
    for (const t of tabs) delete live[t];
    emit();
  },
  /** Where a page that is not open yet starts: the address it was last on, else `url`. */
  start: (tab: string, url: string) => read<string | null>(key(tab), null) ?? url,
};

export const useWebTitles = () => useSyncExternalStore(subscribe, () => live);
