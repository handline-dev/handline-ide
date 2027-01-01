// The one action a daemon warning asks for, the same on its line beside the bell and on its row in it: Sign in, Open device or Open chat.
import { LogIn, HardDrive, MessageSquare } from 'lucide-react';
import type { ReactNode } from 'react';
import { useCluster } from '#src/connection/clusters.tsx';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { openSettings } from '#src/settings/open.ts';

export type WarningAction = { label: string; icon: ReactNode; run: () => void };
export type WarningAbout = { kind: string; account?: string | null; agent?: string | null; machine?: string | null };

/** What a warning asks of the person; null for one that asks nothing (a notice). */
export function useWarningAction(): (w: WarningAbout) => WarningAction | null {
  // eslint-disable-next-line no-restricted-syntax -- a button's own click on the bar or a row that is not itself openable
  const openTab = useOpenTab();
  const cluster = useCluster();
  return (w) => {
    if (w.kind === 'login')
      return {
        label: 'Sign in',
        icon: <LogIn size={14} />,
        run: () => openSettings({ section: 'accounts', account: w.account ?? undefined }),
      };
    if (w.kind === 'disk' || w.kind === 'slow')
      return {
        label: 'Open device',
        icon: <HardDrive size={14} />,
        run: () => openSettings({ section: 'devices', device: w.machine ?? undefined, cluster }),
      };
    const agent = w.agent;
    if (w.kind === 'delivery' && agent)
      return {
        label: 'Open chat',
        icon: <MessageSquare size={14} />,
        run: () => openTab(chatOf(agent), 'here'),
      };
    return null;
  };
}
