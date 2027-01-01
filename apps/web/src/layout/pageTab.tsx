// The app's own pages that open as a tab, Requests, Usage, Help, Unread, Settings and a joined cluster's own page: none takes an agent or an id.
import { mountKey, requestsRoute } from '#src/layout/address.ts';
import { ClusterWelcome } from '#src/connection/ClusterWelcome.tsx';
import { Help } from '#src/help/Help.tsx';
import { RequestsTab } from '#src/requests/RequestsTab.tsx';
import { UnreadTab } from '#src/sidebar/UnreadTab.tsx';
import { Usage } from '#src/usage/Usage.tsx';
import { Running } from '#src/usage/Running.tsx';
import { SettingsWindow } from '#src/settings/SettingsWindow.tsx';

export function PageTab({ opens }: { opens?: string | null }) {
  if (opens && mountKey(opens) === 'requests') return <RequestsTab chosen={requestsRoute(opens)} />;
  if (opens === 'usage') return <Usage />;
  if (opens === 'running') return <Running />;
  if (opens === 'help') return <Help />;
  if (opens === 'unread') return <UnreadTab />;
  if (opens === 'preferences') return <SettingsWindow />;
  if (opens === 'welcome') return <ClusterWelcome />;
  return null;
}
