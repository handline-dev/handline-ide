// The tab-strip mark of a tab an agent can hold (ui/AgentHold.tsx's TabHoldMark), read from what the app knows of it even while the
// tab is in the background: a Web tab from its page's notices, a Browser/Simulator from the agent's screens, a terminal from its input.
import { activityOf } from '@handline/app-core/shared';
import { useAgents } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import { useSyncExternalStore } from 'react';
import { ownedBy } from '#src/layout/kinds.tsx';
import { isWebTab } from '#src/layout/webTabsHere.tsx';
import { useHeldByPhone } from '#src/tools/phoneHold.ts';
import { IDLE_MS, webAgents } from '#src/tools/webAgents.ts';
import { TabHoldMark, useIdleSince, type TabHoldState } from '#src/ui/AgentHold.tsx';

export function TabHold({ tab, opens, agent }: { tab: string; opens: string | undefined; agent: string | null }) {
  if (isWebTab(opens)) return <WebHold tab={tab} />;
  const kind = ownedBy(opens ?? '')?.kind ?? opens;
  const who = ownedBy(opens ?? '')?.agent ?? agent;
  if (!who || (kind !== 'screen' && kind !== 'shell')) return null;
  return <AgentTabHold agent={who} kind={kind} />;
}

function WebHold({ tab }: { tab: string }) {
  const d = useSyncExternalStore(webAgents.subscribe, () => webAgents.get().tabs[tab]);
  const onPhone = useHeldByPhone(d?.agent, tab);
  const idle = useIdleSince(d?.look?.at ?? null, IDLE_MS);
  if (onPhone) return <span className="shrink-0 text-xs text-muted">· on iPhone</span>;
  return <TabHoldMark state={!d?.agent ? null : d.held ? 'waits' : idle ? 'idle' : 'agent'} />;
}

function AgentTabHold({ agent, kind }: { agent: string; kind: 'screen' | 'shell' }) {
  const store = useStore();
  const a = useAgents().data?.agents.find((x) => x.key === agent);
  let state: TabHoldState = null;
  if (a && kind === 'screen') {
    const screens = a.screens ?? [];
    state = screens.some((s) => s.in_use) ? 'agent' : screens.length ? 'idle' : null;
  } else if (a?.session_mode_now) {
    const people = (a.input_holders ?? []).filter((h) => h.kind !== 'daemon');
    state = people.some((h) => h.name === store.callerName)
      ? 'waits'
      : people.length
        ? null
        : activityOf(a) === 'working'
          ? 'agent'
          : 'idle';
  }
  return <TabHoldMark state={state} />;
}
