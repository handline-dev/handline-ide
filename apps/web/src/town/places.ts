// The town's own places (city.ts names them, landmarks.ts builds them): what their signs say, what the city shows of them that changes
// (the mailbox's flag), and what each opens. Settings covers the town; the rest open as the town's windows.
import { unreadCount } from '@handline/app-core';
import { useAgents } from '@handline/app-data';
import { openSettings } from '#src/settings/open.ts';
import { BOARD, HALL, HELP, MAIL } from '#src/town/city.ts';
import type { Sign } from '#src/town/Signs.tsx';
import type { Live } from '#src/town/street.ts';

const blank = { sub: '', decisions: 0, waiting: 0, stopped: 0, more: 0 };

/** What each place opens: Settings over the town, or the kind of tab it shows in the town's windows, with its title. */
const OPENS: Record<string, { opens: string; title: string } | 'settings'> = {
  [HALL]: 'settings',
  [BOARD]: { opens: 'tasks', title: 'Tasks' },
  [HELP]: { opens: 'help', title: 'Help' },
  [MAIL]: { opens: 'unread', title: 'Unread' },
};
export const isPlace = (key: string) => key in OPENS;

/** The places' signs, what the city shows of them now, and `open`, which takes a place's key and `show` (the town's windows). */
export function usePlaces() {
  const agents = useAgents().data?.agents ?? [];
  const unread = unreadCount(agents);
  const signs: Record<string, Sign> = {
    [HALL]: { ...blank, name: 'Settings' },
    [MAIL]: { ...blank, name: 'Requests', decisions: unread, action: true },
    [BOARD]: { ...blank, name: 'Tasks', action: true },
    [HELP]: { ...blank, name: 'Help', action: true },
  };
  const live: Live = { mail: unread > 0 };
  const open = (key: string, show: (opens: string, title: string) => void) => {
    const to = OPENS[key];
    if (to === 'settings') openSettings();
    else if (to) show(to.opens, to.title);
  };
  return { signs, live, open };
}
