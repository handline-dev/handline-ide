// The app's own pages that open as a tab, Requests, Usage, Help and Unread: none takes an agent or an id.
import { mountKey, requestsRoute } from '#src/layout/address.ts';
import { Help } from '#src/help/Help.tsx';
import { RequestsTab } from '#src/requests/RequestsTab.tsx';
import { UnreadTab } from '#src/sidebar/UnreadTab.tsx';
import { Usage } from '#src/usage/Usage.tsx';

export function PageTab({ opens }: { opens?: string | null }) {
  if (opens && mountKey(opens) === 'requests') return <RequestsTab chosen={requestsRoute(opens)} />;
  if (opens === 'usage') return <Usage />;
  if (opens === 'help') return <Help />;
  if (opens === 'unread') return <UnreadTab />;
  return null;
}
