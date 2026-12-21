// A tab's address may carry the view's choice (requests/<row>); the tab itself is its address without it.

/** The Requests tab with row `key` chosen (requests/<key>), or bare. */
export const requestsOf = (key: string | null) => (key ? `requests/${key}` : 'requests');
/** The chosen row of a Requests address, or null. */
export const requestsRoute = (kind: string) => (kind.startsWith('requests/') ? kind.slice('requests/'.length) : null);

/** A workspace page on its Settings tab (ws:<key>/settings), or on Overview (ws:<key>). */
export const workspacePageOf = (key: string, tab: 'overview' | 'settings') => (tab === 'settings' ? `ws:${key}/settings` : `ws:${key}`);
const WS_SETTINGS = /^(?<place>ws:[^/]+)\/settings$/;
/** The tab a workspace address shows. */
export const workspaceTab = (opens: string): 'overview' | 'settings' => (WS_SETTINGS.test(opens) ? 'settings' : 'overview');

/** The place an address shows: the address without its inner route (requests/<row> is requests, ws:<key>/settings is ws:<key>), in the
 *  cluster it names (@<cluster>/requests/<row> is @<cluster>/requests). */
export function placeOf(opens: string): string {
  const cluster = /^@[^/]+\//.exec(opens)?.[0] ?? '';
  const own = opens.slice(cluster.length);
  return cluster + (own.startsWith('requests/') ? 'requests' : (WS_SETTINGS.exec(own)?.groups?.place ?? own));
}

/** A kind as its view is mounted and as its tab is matched: the view's choice changes neither. */
export const mountKey = (kind: string | undefined) => (kind === undefined ? kind : placeOf(kind));

/** Whether a tab at `opens` is the one `asked` names: the same address, or the bare tab asked while a choice is in its address. */
export const sameTab = (opens: string | undefined, asked: string) => opens === asked || (!!opens && mountKey(opens) === asked);
