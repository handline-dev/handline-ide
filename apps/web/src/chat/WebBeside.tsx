// The agent's Web tabs from its chat: one it asked for goes beside the chat when the chat shows.
import { useEffect, useSyncExternalStore } from 'react';
import { webOf } from '#src/layout/kinds.tsx';
import type { Open } from '#src/layout/openTab.tsx';
import { laidTrees } from '#src/persist/laid.ts';
import { tabIds } from '#src/persist/tabState.ts';
import { webAgents } from '#src/tools/webAgents.ts';

// Tabs asked into a layout this frame, before it holds them: the same chat drawn twice does not ask twice.
const asking = new Set<string>();

/** Puts the Web tabs kept for `agent` (laid at the root when it asked, webPages' openAsked) beside its chat, the composer keeping the
 * focus. The tab keeps its id, so its page goes on as it is. */
export function useWebTabBeside(agent: string, openTab: Open) {
  const kept = useSyncExternalStore(webAgents.subscribe, () => webAgents.get().kept);
  const key = kept
    .filter((k) => k.agent === agent)
    .map((k) => `${k.tab} ${k.url}`)
    .join('\n');
  useEffect(() => {
    if (!key) return;
    const laid = new Set(tabIds(laidTrees()).split(' '));
    const asked: string[] = [];
    const had = document.activeElement as HTMLElement | null;
    for (const line of key.split('\n')) {
      const [tab, url] = [line.slice(0, line.indexOf(' ')), line.slice(line.indexOf(' ') + 1)];
      // A kept tab is in no layout: one asked in before and still kept never made it, so it is asked again.
      if (asking.has(tab) || laid.has(tab)) continue;
      asking.add(tab);
      asked.push(tab);
      openTab(webOf(url), 'side', { id: tab });
    }
    requestAnimationFrame(() => {
      for (const t of asked) asking.delete(t);
      had?.focus();
    });
  }, [key, openTab]);
}
