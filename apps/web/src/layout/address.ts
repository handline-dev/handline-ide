// A tab's address may carry the view's choice (requests/<row>); the tab itself is its address without it.

/** The Requests tab with row `key` chosen (requests/<key>), or bare. */
export const requestsOf = (key: string | null) => (key ? `requests/${key}` : 'requests');
/** The chosen row of a Requests address, or null. */
export const requestsRoute = (kind: string) => (kind.startsWith('requests/') ? kind.slice('requests/'.length) : null);

/** The place an address shows: the address without its inner route (requests/<row> is requests). */
export const placeOf = (opens: string) => (opens.startsWith('requests/') ? 'requests' : opens);

/** A kind as its view is mounted and as its tab is matched: the view's choice changes neither. */
export const mountKey = (kind: string | undefined) => (kind === undefined ? kind : placeOf(kind));

/** Whether a tab at `opens` is the one `asked` names: the same address, or the bare tab asked while a choice is in its address. */
export const sameTab = (opens: string | undefined, asked: string) => opens === asked || (!!opens && mountKey(opens) === asked);
