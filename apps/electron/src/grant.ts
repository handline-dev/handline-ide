// What the shell tells its page about the daemon it owns: the device token, the one host the page may reach over plain ws, and why the
// daemon is not up when it is not, so the page shows that instead of a refusal to connect to an address nothing listens on.

export interface Grant {
  token: string | null;
  ownHost: string | null;
  failure: string | null;
  /** The shell is still getting this device's token: the page waits for it (onToken) instead of offering pairing. */
  pending: boolean;
  /** Why the shell could not pair itself: the page says it, with Try again, never a pairing form. */
  pairFailure: string | null;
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
