// Each web tab's live page, from its webview's events: the title the tab bar shows, the address it was last on, which a restart
// reopens (kept as `tab/<id>/at`, so it goes with the tab), whether it is loading, where its history goes and a load that failed.
// Never written into the tab's `opens`: changing that is a new tab and a reload.
import { useSyncExternalStore } from 'react';
import { read, write } from '#src/persist/kv.ts';
import { listeners } from '#src/persist/store.ts';

/** A main-frame load that failed: the address, Chromium's error code and its name (ERR_CONNECTION_REFUSED). */
export type Failed = { url: string; code: number; text: string };
export type Live = { title?: string; url?: string; loading?: boolean; back?: boolean; forward?: boolean; failed?: Failed };

const key = (tab: string) => `tab/${tab}/at`;
let live: Record<string, Live> = {};
const { emit, subscribe } = listeners();
const put = (tab: string, l: Live) => {
  live = { ...live, [tab]: l };
  emit();
};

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
    put(tab, { ...live[tab], title });
  },
  /** The page moved to `url`: a new page has no title until it says one, and a page that loads is no failure. */
  at(tab: string, url: string, main = true) {
    if (!/^https?:/.test(url)) return;
    write(key(tab), url);
    put(tab, main ? { ...live[tab], url, title: undefined, failed: undefined } : { ...live[tab], url });
  },
  /** Whether the page is loading and where its history goes. */
  state(tab: string, s: Pick<Live, 'loading' | 'back' | 'forward'>) {
    const l = live[tab];
    if (l && l.loading === s.loading && l.back === s.back && l.forward === s.forward) return;
    put(tab, { ...l, ...s });
  },
  /** The page could not load `f.url`: the tab shows why in place of a blank page, and a restart tries the address again. */
  failed(tab: string, f: Failed) {
    if (!/^https?:/.test(f.url)) return;
    write(key(tab), f.url);
    put(tab, { ...live[tab], url: f.url, title: undefined, failed: f });
  },
  /** The page's state now, read outside React (the layer that lays pages out). */
  peek: (tab: string): Live | undefined => live[tab],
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
