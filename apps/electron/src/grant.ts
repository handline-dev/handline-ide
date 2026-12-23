// What the shell tells its page about the daemon it owns: the device token, the one host the page may reach over plain ws, and why the
// daemon is not up when it is not, so the page shows that instead of a refusal to connect to an address nothing listens on.

import type { Removed } from '#src/joined.ts';

export interface Grant {
  token: string | null;
  ownHost: string | null;
  failure: string | null;
  /** The shell is still getting this device's token: the page waits for it (onToken) instead of offering pairing. */
  pending: boolean;
  /** Why the shell could not pair itself: the page says it, with Try again, never a pairing form. */
  pairFailure: string | null;
}

/** What the page is told when it asks for a token again; `removed` when the cluster this Mac joined no longer knows its token. */
export interface TokenAgain {
  token: string | null;
  failure: string | null;
  removed?: true;
  removal?: Pick<Removed, 'cluster' | 'by' | 'at'>;
}

/** Another token for a page whose `refused` one was: on a home that joined a cluster the one it keeps there now (`joined`), as its own
 * daemon is a runner, which pairs nothing; else this Mac's own (`own`), paired anew only when that is the one refused (or none is named):
 * a Leave has the cluster refuse the token the join kept, and this Mac's own is still good. */
export async function tokenAgain({
  refused,
  joined,
  own,
  pair,
  removed,
}: {
  refused: string | null;
  joined: string | null;
  own: string | null;
  pair: (again: boolean) => Promise<TokenAgain>;
  removed: () => Removed | null;
}): Promise<TokenAgain> {
  if (joined === null) return pair(refused === null || refused === own);
  if (joined !== refused) return { token: joined, failure: null };
  const mark = removed();
  return {
    token: null,
    failure: null,
    removed: true,
    ...(mark && { removal: { cluster: mark.cluster, by: mark.by, at: mark.at } }),
  };
}

/** The token of the app on a master's own Mac: that Mac's own device's (`own`), so the app is part of the Mac's row and not a device
 * of its own, unless that one is the token just refused; else a pairing of its own. */
export async function ownOrPair({
  own,
  refused,
  pair,
}: {
  own: string | null;
  refused: string | null;
  pair: () => Promise<TokenAgain>;
}): Promise<TokenAgain> {
  return own && own !== refused ? { token: own, failure: null } : pair();
}

export function grant({
  token,
  ownHost,
  owner,
  pending = false,
  pairFailure = null,
}: {
  token: string | null;
  ownHost: string | null;
  owner: { state: string; reason: string };
  pending?: boolean;
  pairFailure?: string | null;
}): Grant {
  const failure = owner.state === 'failed' ? owner.reason || 'Handline service did not start' : null;
  return { token, ownHost, failure, pending: pending && !token && !failure, pairFailure: token ? null : pairFailure };
}
