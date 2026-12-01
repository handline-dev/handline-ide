// The app's own pages that open as a tab, Requests and Usage: none takes an agent or an id.
import { RequestsTab } from '#src/requests/RequestsTab.tsx';
import { Usage } from '#src/usage/Usage.tsx';

export function PageTab({ opens }: { opens?: string | null }) {
  if (opens === 'requests') return <RequestsTab />;
  if (opens === 'usage') return <Usage />;
  return null;
}
