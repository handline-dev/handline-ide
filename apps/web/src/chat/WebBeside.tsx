// The agent's Web tabs from its chat: one it asks for opens beside the chat while the chat shows, and the chat says when the
// person's use of the page paused it.
import { Pause } from 'lucide-react';
import { useEffect, useSyncExternalStore } from 'react';
import { webOf } from '#src/layout/kinds.tsx';
import { webAgents } from '#src/tools/webAgents.ts';
import { useContinue } from '#src/tools/WebDrive.tsx';
import { Button } from '#src/ui/Button.tsx';

/** The asks a tab was opened for: each opens one tab, however often the chat draws. */
const opened = new Set<string>();

/** Opens the Web tabs `agent` asked for beside its chat, the composer keeping the focus. Mounted only while the chat shows: one asked
 * for meanwhile waits for it. The new tab takes the ask by its address (webPages' claim). */
export function useWebTabBeside(agent: string, openTab: (opens: string, how: 'side') => void) {
  const asked = useSyncExternalStore(webAgents.subscribe, () => webAgents.get().opening);
  const mine = asked.filter((o) => o.agent === agent);
  const key = mine.map((o) => `${o.open} ${o.url}`).join('\n');
  useEffect(() => {
    if (!key) return;
    const had = document.activeElement as HTMLElement | null;
    for (const line of key.split('\n')) {
      const [open, url] = [line.slice(0, line.indexOf(' ')), line.slice(line.indexOf(' ') + 1)];
      if (opened.has(open)) continue;
      opened.add(open);
      openTab(webOf(url), 'side');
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
