// A layout's side of the Web tabs agents use: the tab marked while one drives it, and closed when its agent lets go of it.
import { Globe, Pause } from 'lucide-react';
import { useEffect, useSyncExternalStore, type ReactNode } from 'react';
import { panes, type Action, type Node } from '#src/layout/tree.ts';
import { webAgents } from '#src/tools/webAgents.ts';
import { useNameOf } from '@handline/app-data';

/** Closes the tabs here the daemon said an agent let go of (webtab_close). */
export function useWebTabCloses(root: Node, dispatch: (a: Action) => void) {
  const closing = useSyncExternalStore(webAgents.subscribe, () => webAgents.get().closing);
  useEffect(() => {
    for (const p of panes(root))
      for (const t of p.tabs)
        if (closing.includes(t.id)) {
          dispatch({ type: 'closeTab', pane: p.id, tab: t.id });
          webAgents.closed(t.id);
        }
  }, [closing, root, dispatch]);
}

let revealing: string | null = null;
const revealSubs = new Set<() => void>();
/** Brings up the Web tab `tab` where it is, as the chat's screen button asks. */
export const revealWebTab = (tab: string) => {
  revealing = tab;
  revealSubs.forEach((f) => f());
};
const onReveal = (f: () => void) => {
  revealSubs.add(f);
  return () => void revealSubs.delete(f);
};

/** Selects the Web tab revealWebTab asked for, when it is in this layout. */
export function useWebTabReveal(root: Node, dispatch: (a: Action) => void) {
  const tab = useSyncExternalStore(onReveal, () => revealing);
  useEffect(() => {
    if (!tab) return;
    const p = panes(root).find((x) => x.tabs.some((t) => t.id === tab));
    if (p) dispatch({ type: 'select', pane: p.id, tab });
    revealing = null;
    revealSubs.forEach((f) => f());
  }, [tab, root, dispatch]);
}

/** A Web tab's icon: a dot on it while an agent drives it, a pause while the person's use holds the agent. */
export function WebTabIcon({ tab, base }: { tab: string; base: ReactNode }) {
  const d = useSyncExternalStore(webAgents.subscribe, () => webAgents.get().tabs[tab]);
  const nameOf = useNameOf();
  const who = d?.agent ? nameOf(d.agent) : null;
  // Hovering says who has the page now.
  if (d?.held)
    return (
      <span className="inline-flex" title={who ? `You are using this page · ${who} waits` : 'You are using this page'}>
        <Pause size={14} className="text-accent" aria-label="Agent paused" />
      </span>
    );
  if (!who) return <>{base}</>;
  return (
    <span className="relative inline-flex" aria-label="An agent is using this page" title={`${who} is using this page`}>
      <Globe size={14} />
      <span className="absolute -top-0.5 -right-0.5 size-1.5 rounded-full bg-accent" aria-hidden />
    </span>
  );
}

export const isWebTab = (opens?: string) => opens === 'web' || !!opens?.startsWith('web:');
