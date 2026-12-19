// A comment that asks the person to use an agent's page: Open page brings it up, the agent's Web tab when this app holds it, else the
// agent's screen view.
import { useAgents } from '@handline/app-data';
import type { AgentScreen } from '@handline/client';
import { Globe } from 'lucide-react';
import { useShowWeb } from '#src/chat/agent/ScreenJump.tsx';
import { withAgent } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { pickScreen } from '#src/tools/screenPick.ts';
import { useWebTabsHere } from '#src/tools/webHere.ts';
import { Button } from '#src/ui/Button.tsx';

/** The props that make an element bring up `agent`'s browser page `screen`: its Web tab where this app holds it, else its screen view. */
export function usePageOpen(agent: string, screen: AgentScreen | undefined) {
  const tabs = useWebTabsHere();
  const showWeb = useShowWeb();
  const view = useOpenable(withAgent('screen', agent), { focus: () => pickScreen(agent, 'browser') });
  const tab = screen?.web_tab;
  return tab && tabs.has(tab) ? { onClick: () => showWeb(tab, screen.url) } : view;
}

export function OpenPage({ agent }: { agent: string }) {
  const screen = useAgents()
    .data?.agents.find((a) => a.key === agent)
    ?.screens?.find((s) => s.source === 'browser');
  const props = usePageOpen(agent, screen);
  if (!screen) return null;
  return (
    <Button size="sm" icon={<Globe />} title={screen.url} {...props}>
      Open page
    </Button>
  );
}
