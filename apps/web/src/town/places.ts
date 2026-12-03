// The town's own places (city.ts names them, landmarks.ts builds them): what their signs say, what the city shows of them that changes
// (the power station's meter, the mailbox's flag, the queue at the HQ's door), and what each opens. Settings covers the town; the rest
// open as the town's windows.
import { unreadCount } from '@handline/app-core';
import { useAccounts, useAgents } from '@handline/app-data';
import type { AgentView, PendingRequest } from '@handline/client';
import { useRequests } from '#src/requests/data.ts';
import { turnOpens } from '#src/requests/rows.tsx';
import { isAlert } from '#src/requests/warnings.ts';
import { openSettings } from '#src/settings/open.ts';
import { weekUsagePct } from '#src/sidebar/status.ts';
import { BOARD, HALL, HELP, MAIL, POWER, QUEUE } from '#src/town/city.ts';
import { figureRows } from '#src/town/sheet.ts';
import type { Sign } from '#src/town/Signs.tsx';
import type { Live } from '#src/town/street.ts';

/** One waiting for the founder, in the queue: its figure's row, and what its first request opens. */
export type Waiting = { key: string; name: string; row: number; opens: string; title: string };

const blank = { sub: '', decisions: 0, waiting: 0, stopped: 0, more: 0 };

/** What each place opens: Settings over the town, or the kind of tab it shows in the town's windows, with its title. */
const OPENS: Record<string, { opens: string; title: string } | 'settings'> = {
  [HALL]: 'settings',
  [POWER]: { opens: 'usage', title: 'Usage' },
  [BOARD]: { opens: 'tasks', title: 'Tasks' },
  [HELP]: { opens: 'help', title: 'Help' },
  [MAIL]: { opens: 'unread', title: 'Unread' },
  [QUEUE]: { opens: 'requests', title: 'Requests' },
};
export const isPlace = (key: string) => key in OPENS;

/** The agents asking the founder something, each once, in the order their first request stands in Requests. */
export function queueOf(turn: readonly PendingRequest[], agents: readonly AgentView[]): Waiting[] {
  const rows = figureRows(agents);
  const out: Waiting[] = [];
  for (const p of turn) {
    const a = p.agent ? agents.find((x) => x.key === p.agent || x.name === p.agent) : undefined;
    const row = a && rows.get(a.key);
    if (!a || row === undefined || out.some((w) => w.key === a.key)) continue;
    out.push({ key: a.key, name: a.name, row, opens: turnOpens(p, a.key) ?? 'requests', title: p.title });
  }
  return out;
}

/** The places' signs, what the city shows of them now, the queue, and `open`, which takes a place's key and `show` (the town's windows). */
export function usePlaces() {
  const agents = useAgents().data?.agents ?? [];
  const used = weekUsagePct(useAccounts().data?.accounts ?? []);
  const turn = useRequests().turn.filter((p) => !isAlert(p));
  const left = used === null ? null : 100 - used;
  const unread = unreadCount(agents);
  const signs: Record<string, Sign> = {
    [HALL]: { ...blank, name: 'Settings' },
    [POWER]: { ...blank, name: 'Usage', sub: left === null ? '' : `Week ${left}% left` },
    [MAIL]: { ...blank, name: 'Mail', decisions: unread, action: true },
    // Its count is on the HQ's screen (WaitsBoard.tsx), not beside its sign too.
    [QUEUE]: { ...blank, name: 'Requests', action: true },
    [BOARD]: { ...blank, name: 'Tasks', action: true },
    [HELP]: { ...blank, name: 'Help', action: true },
  };
  const live: Live = { left, mail: unread > 0 };
  const open = (key: string, show: (opens: string, title: string) => void) => {
    const to = OPENS[key];
    if (to === 'settings') openSettings();
    else if (to) show(to.opens, to.title);
  };
  return { signs, live, queue: queueOf(turn, agents), open };
}
