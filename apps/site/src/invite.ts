export interface Invite {
  from: string;
  cluster: string;
  role: string;
  /** The day it stops working, "Dec 26", when the link says. */
  until: string;
  /** The link as it was sent, for pasting into the app. */
  link: string;
  /** The same invite as the desktop app takes it. */
  openUrl: string;
}

const roles = new Map([
  ['owner', 'Owner'],
  ['member', 'Member'],
]);

const day = (unix: string | null) => {
  const s = Number(unix);
  return unix && Number.isFinite(s) && s > 0 ? new Date(s * 1000).toLocaleDateString('en-US', { month: 'short', day: 'numeric' }) : '';
};

/** An invite link's page address, /join/<ticket>#from=&cluster=&role=&until=, read; null for any other page. A browser never sends the
 * part after # to the server, so the names stay in the link. It goes on to the app unchanged. */
export function readInvite({
  origin = 'https://handline.dev',
  pathname,
  hash,
}: {
  origin?: string;
  pathname: string;
  hash: string;
}): Invite | null {
  const ticket = /^\/join\/(?<ticket>[^/]+)\/?$/.exec(pathname)?.groups?.ticket;
  if (!ticket) return null;
  const q = new URLSearchParams(hash.slice(1));
  return {
    from: q.get('from')?.trim() ?? '',
    cluster: q.get('cluster')?.trim() ?? '',
    role: roles.get(q.get('role') ?? '') ?? '',
    until: day(q.get('until')),
    link: `${origin}/join/${ticket}${hash}`,
    openUrl: `handline://join/${ticket}${hash}`,
  };
}
