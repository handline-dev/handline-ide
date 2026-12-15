// An agent's page that runs elsewhere (the app on another Mac, or its own browser) shows as pictures; one press brings it into a Web tab
// here, where the agent goes on in it. Never moved by itself.
import { useAgents, useRead } from '@handline/app-data';
import type { AgentScreen } from '@handline/client';
import { useState, useSyncExternalStore } from 'react';
import { webOf } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { write } from '#src/persist/kv.ts';
import { newId } from '#src/layout/tree.ts';
import { shell } from '#src/shell.ts';
import { giveHere, hereFailed, useWebTabsHere } from '#src/tools/webHere.ts';

/** Whether a press can bring the page here: this app holds agents' pages (the desktop app's webview), the agent runs on the master
 * (an agent on a joined Mac has no Web tab of this app yet), no Web tab here holds the page already, and it has an address. */
export function canBringHere(o: { holdsPages: boolean; onMaster: boolean; held: boolean; url: string | undefined }): boolean {
  return o.holdsPages && o.onMaster && !o.held && !!o.url;
}

/** Whether Open here shows for the agent's browser screen. */
export function useCanBringHere(agent: string, screen: AgentScreen | undefined): boolean {
  const here = useWebTabsHere();
  const view = useAgents().data?.agents.find((a) => a.key === agent);
  const master = useRead('node.status', {}).data?.nodes.find((n) => n.self)?.id;
  return canBringHere({
    holdsPages: !!shell()?.webview && !!shell()?.webTabsReady,
    onMaster: !view?.held_on || view.held_on.node === master,
    held: !!screen?.web_tab && here.has(screen.web_tab),
    url: screen?.url,
  });
}

/** Opens the agent's page at `url` in a new Web tab here, which the agent is given (webtab.here); busy until it is, or it failed. */
export function useOpenHere(agent: string) {
  // eslint-disable-next-line no-restricted-syntax -- the new tab's id goes to the shell with the agent, which useOpenable cannot pass
  const openTab = useOpenTab();
  const [tab, setTab] = useState<string | null>(null);
  const failed = useSyncExternalStore(hereFailed.subscribe, () => (tab ? hereFailed.has(tab) : false));
  const open = (url: string) => {
    const id = newId();
    write(`tab/${id}/from`, agent);
    giveHere(id, agent);
    setTab(id);
    openTab(webOf(url), 'side', { id });
  };
  return { open, busy: !!tab && !failed };
}
