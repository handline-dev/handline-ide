// What the shell's navigate means on the page: the app menu (Go, Settings, View's IDE and Town), the tray and a clicked notice each name a screen and maybe an
// id (the daemon's notice targets). Kept as data, so where each lands is tested apart from how the page opens it.
import type { NavigateTo } from '@handline/app-core/shared';
import type { AppMode } from '#src/layout/appMode.ts';
import { labelOf, proposalOf, taskOf } from '#src/layout/kinds.tsx';

export type Route =
  | { to: 'settings'; section?: 'devices' }
  | { to: 'page'; opens: string; label: string }
  | { to: 'agent'; key: string }
  | { to: 'agents' }
  | { to: 'join'; link: string }
  | { to: 'team'; id: string; name: string }
  | { to: 'mode'; mode: AppMode };

const page = (opens: string): Route => ({ to: 'page', opens, label: labelOf(opens) });
const num = (id: string) => (/^\d+$/.test(id) ? Number(id) : null);

/** An invite page's Open Handline, as the shell passes it: handline://team/<id>#name=<team>. */
function teamOf(link: string): Route | null {
  const m = /^handline:\/\/team\/(?<id>[^/?#]+)(?:#(?<hash>.*))?$/.exec(link)?.groups;
  return m?.id ? { to: 'team', id: m.id, name: new URLSearchParams(m.hash ?? '').get('name') ?? '' } : null;
}

/** Where a navigate goes; null for a screen the page does not know or one missing the id it needs. */
export function routeOf({ screen, id }: NavigateTo): Route | null {
  const n = num(id);
  switch (screen) {
    case 'join':
      return id ? { to: 'join', link: id } : null;
    case 'account-team':
      return teamOf(id);
    case 'mode':
      return id === 'ide' || id === 'town' ? { to: 'mode', mode: id } : null;
    case 'settings':
      return { to: 'settings' };
    case 'devices':
      return { to: 'settings', section: 'devices' };
    case 'team':
      return { to: 'agents' };
    case 'agent':
      return id ? { to: 'agent', key: id } : null;
    case 'task':
    case 'tasks':
      return n !== null ? page(taskOf(n)) : page('tasks');
    case 'proposals':
      return n !== null ? page(proposalOf(n)) : page('requests');
    case 'requests':
    case 'inbox':
      return page('requests');
    case 'stats':
    case 'account':
    case 'usage':
      return page('usage');
    default:
      return null;
  }
}
