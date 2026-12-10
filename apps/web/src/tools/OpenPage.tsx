// A comment that asks the person to use an agent's page: Open page brings it up, the agent's Web tab when this app holds it, else the
// agent's screen view.
import { useAgents } from '@handline/app-data';
import { Globe } from 'lucide-react';
import { useSyncExternalStore } from 'react';
import { useShowWeb } from '#src/chat/agent/ScreenJump.tsx';
import { withAgent } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { pickScreen } from '#src/tools/screenPick.ts';
import { webAgents, webTabHere } from '#src/tools/webAgents.ts';
import { Button } from '#src/ui/Button.tsx';

export function OpenPage({ agent }: { agent: string }) {
  const screen = useAgents()
    .data?.agents.find((a) => a.key === agent)
    ?.screens?.find((s) => s.source === 'browser');
  const tabs = useSyncExternalStore(webAgents.subscribe, webAgents.get);
  const showWeb = useShowWeb();
  const view = useOpenable(withAgent('screen', agent), { focus: () => pickScreen(agent, 'browser') });
  if (!screen) return null;
  const tab = screen.web_tab;
  const props = tab && webTabHere(tabs, tab) ? { onClick: () => showWeb(tab, screen.url) } : view;
  return (
    <Button size="sm" icon={<Globe />} title={screen.url} {...props}>
      Open page
    </Button>
  );
}
