// Each web tab's page size, kept per tab and told to the shell with the pane it is drawn in: the person's pick in the tab's menu and an
// agent's hl browser viewport (a webtab_size notice) are one value.
import type { WebSize } from '@handline/app-core/shared';
import { useSyncExternalStore } from 'react';
import { read, write } from '#src/persist/kv.ts';
import { listeners } from '#src/persist/store.ts';
import { shell } from '#src/shell.ts';

const key = (tab: string) => `tab/${tab}/size`;
const sizes = new Map<string, WebSize | null>();
const panes = new Map<string, WebSize>();
const { emit, subscribe } = listeners();

const get = (tab: string): WebSize | null => {
  if (!sizes.has(tab)) {
    const saved = read<WebSize | null>(key(tab), null);
    sizes.set(tab, saved);
  }
  return sizes.get(tab) ?? null;
};
const tell = (tab: string) => {
  const pane = panes.get(tab);
  void shell()
    ?.webTabSize?.({ tab, size: get(tab), ...(pane ? { pane } : {}) })
    .catch(() => undefined); // the next resize tells it again
};

export const webSizes = {
  get,
  /** The person's pick; the shell is told. */
  set(tab: string, size: WebSize | null) {
    sizes.set(tab, size);
    write(key(tab), size ?? undefined);
    emit();
    tell(tab);
  },
  /** An agent's size, which the shell already holds. */
  agent(tab: string, size: WebSize | null) {
    sizes.set(tab, size);
    write(key(tab), size ?? undefined);
    emit();
  },
  /** The box the tab's page is drawn in, in whole pixels. */
  pane(tab: string, width: number, height: number) {
    const w = Math.round(width);
    const h = Math.round(height);
    const p = panes.get(tab);
    if (w < 1 || h < 1 || (p?.width === w && p.height === h)) return;
    panes.set(tab, { width: w, height: h });
    tell(tab);
  },
};

export function useWebSize(tab: string): WebSize | null {
  return useSyncExternalStore(subscribe, () => get(tab));
}
