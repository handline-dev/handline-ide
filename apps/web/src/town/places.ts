// The town's own places (city.ts names them, landmarks.ts builds them): what their signs say, what the city shows of them that changes
// (the mailbox's flag), and what each opens, in the town's windows.
import { unreadCount } from '@handline/app-core/shared';
import { useAgents } from '@handline/app-data';
import { BOARD, HELP, MAIL, SETTINGS } from '#src/town/city.ts';
import type { Sign } from '#src/town/Signs.tsx';
import type { Live } from '#src/town/street.ts';

const blank = { sub: '', decisions: 0, more: 0 };

/** What each place opens: the kind of tab it shows in the town's windows, with its title. */
const OPENS: Record<string, { opens: string; title: string }> = {
  [SETTINGS]: { opens: 'preferences', title: 'Settings' },
  [BOARD]: { opens: 'tasks', title: 'Tasks' },
  [HELP]: { opens: 'help', title: 'Help' },
  [MAIL]: { opens: 'unread', title: 'Unread' },
};
export const isPlace = (key: string) => key in OPENS;
const tabOf = (key: string) => OPENS[key]?.opens;

/** The places' signs, what the city shows of them now, and `open`, which takes a place's key and `show` (the town's windows). */
export function usePlaces() {
  const agents = useAgents().data?.agents ?? [];
  const unread = unreadCount(agents);
  const signs: Record<string, Sign> = {
    [SETTINGS]: { ...blank, name: 'Settings', action: true, drags: tabOf(SETTINGS) },
    [MAIL]: { ...blank, name: 'Unread', decisions: unread, action: true, drags: tabOf(MAIL) },
    [BOARD]: { ...blank, name: 'Tasks', action: true, drags: tabOf(BOARD) },
    [HELP]: { ...blank, name: 'Help', action: true, drags: tabOf(HELP) },
  };
  const live: Live = { mail: unread > 0 };
  const open = (key: string, show: (opens: string, title: string) => void) => {
    const to = OPENS[key];
    if (to) show(to.opens, to.title);
  };
  return { signs, live, open };
}
