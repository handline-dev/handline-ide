// The agent's Web tabs from its chat: one it asked for goes beside the chat when the chat shows, and the chat says when the
// person's use of the page paused it.
import { Pause } from 'lucide-react';
import { useEffect, useSyncExternalStore } from 'react';
import { webOf } from '#src/layout/kinds.tsx';
import { webAgents } from '#src/tools/webAgents.ts';
import { useContinue } from '#src/tools/WebDrive.tsx';
import { Button } from '#src/ui/Button.tsx';

const placed = new Set<string>();

/** Puts the Web tabs kept for `agent` (laid at the root when it asked, webPages' openAsked) beside its chat, the composer keeping the
 * focus. The tab keeps its id, so its page goes on as it is. */
export function useWebTabBeside(agent: string, openTab: (opens: string, how: 'side', id: string) => void) {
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
      openTab(webOf(url), 'side', tab);
    }
    requestAnimationFrame(() => had?.focus());
  }, [key, openTab]);
}

/** The chat's line while the person's press or key holds a Web tab the agent uses. */
export function WebPausedLine({ agent }: { agent: string }) {
  const tab = useSyncExternalStore(
    webAgents.subscribe,
    () => Object.entries(webAgents.get().tabs).find(([, d]) => d.agent === agent && d.held)?.[0] ?? null,
  );
  return tab ? <Paused tab={tab} /> : null;
}

/** Continue is here too: the tab may be out of sight. */
function Paused({ tab }: { tab: string }) {
  const { busy, go } = useContinue(tab);
  return (
    <p className="flex items-center gap-2 text-sm text-muted">
      <Pause size={14} className="text-accent" aria-hidden />
      Paused: you used the page
      <Button variant="secondary" size="sm" busy={busy} onClick={go}>
        Continue
      </Button>
    </p>
  );
}
