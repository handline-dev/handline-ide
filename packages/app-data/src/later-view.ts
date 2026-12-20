// Later's patch of the cached requests.view, so a row moves between turn and later before the daemon's answer.
import type { RequestsCounts, RequestsView, RequestsViewRow } from '@handline/client';
import { laterKey } from '@handline/app-core/requests';
import type { LaterAt } from '@handline/app-core/shared';

type Turned = Pick<RequestsView, 'turn' | 'later' | 'counts'>;

/** Moves one row's count in or out of the founder's turn (`by` 1 or -1); a workspace left with none is dropped. */
function recount(counts: RequestsCounts, row: RequestsViewRow, by: 1 | -1): RequestsCounts {
  const need = row.need !== 'alert' && row.need !== 'running' ? row.need : null;
  const workspaces = { ...counts.workspaces };
  if (row.workspace) {
    const n = (workspaces[row.workspace] ?? 0) + by;
    if (n > 0) workspaces[row.workspace] = n;
    else delete workspaces[row.workspace];
  }
  return { ...counts, turn: counts.turn + by, by: need ? { ...counts.by, [need]: counts.by[need] + by } : counts.by, workspaces };
}

const backAt = (r: RequestsViewRow) => {
  const l = r.later as LaterAt | undefined;
  return l && 'until' in l ? l.until : '\uffff';
};

/** requests.view as a prefs.set of NavPrefs.later leaves it: a row put off until a time still to come leaves turn for later,
 *  and one whose time is past (or cleared) comes back to turn, so the lists move before the daemon's answer. */
export function viewAfterLater<V extends Turned>(view: V, later: Record<string, unknown>, now: number): V {
  let { turn, later: off, counts } = view;
  for (const [key, value] of Object.entries(later)) {
    const at = value as LaterAt | null;
    const back = !at || ('until' in at && Date.parse(at.until) <= now);
    if (back) {
      const row = off.find((r) => laterKey(r) === key);
      if (!row) continue;
      const { later: _gone, ...rest } = row;
      off = off.filter((r) => r !== row);
      turn = [rest, ...turn];
      counts = recount(counts, rest, 1);
      continue;
    }
    const row = turn.find((r) => laterKey(r) === key) ?? off.find((r) => laterKey(r) === key);
    if (!row) continue;
    if (turn.includes(row)) counts = recount(counts, row, -1);
    turn = turn.filter((r) => r !== row);
    off = [...off.filter((r) => r !== row), { ...row, later: at }].sort((a, b) => backAt(a).localeCompare(backAt(b)));
  }
  return { ...view, turn, later: off, counts };
}
