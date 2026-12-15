// The agent's Web tabs from its chat: one it asked for goes beside the chat when the chat shows.
import { useEffect, useSyncExternalStore } from 'react';
import { webOf } from '#src/layout/kinds.tsx';
import type { Open } from '#src/layout/openTab.tsx';
import { webAgents } from '#src/tools/webAgents.ts';

const placed = new Set<string>();

/** Puts the Web tabs kept for `agent` (laid at the root when it asked, webPages' openAsked) beside its chat, the composer keeping the
 * focus. The tab keeps its id, so its page goes on as it is. */
export function useWebTabBeside(agent: string, openTab: Open) {
  const kept = useSyncExternalStore(webAgents.subscribe, () => webAgents.get().kept);
  const key = kept
    .filter((k) => k.agent === agent)
    .map((k) => `${k.tab} ${k.url}`)
    .join('\n');
  useEffect(() => {
    for (const t of placed) if (!webAgents.get().kept.some((k) => k.tab === t)) placed.delete(t);
    if (!key) return;
    const had = document.activeElement as HTMLElement | null;
    for (const line of key.split('\n')) {
      const [tab, url] = [line.slice(0, line.indexOf(' ')), line.slice(line.indexOf(' ') + 1)];
      // Once: the same chat drawn twice, or drawn again before the layout has the tab (the sweep unkeeps it then).
      if (placed.has(tab)) continue;
      placed.add(tab);
      openTab(webOf(url), 'side', { id: tab });
    }
    requestAnimationFrame(() => had?.focus());
  }, [key, openTab]);
}
