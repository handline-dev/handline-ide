export interface Invite {
  from: string;
  cluster: string;
  role: string;
  /** The same invite as the desktop app takes it. */
  openUrl: string;
}

const roles = new Map([
  ['owner', 'Owner'],
  ['member', 'Member'],
]);

/** An invite link's page address, /join/<ticket>#from=&cluster=&role=, read; null for any other page. A browser never sends the part
 * after # to the server, so the names stay in the link. It goes on to the app unchanged. */
export function readInvite({ pathname, hash }: { pathname: string; hash: string }): Invite | null {
  const ticket = /^\/join\/(?<ticket>[^/]+)\/?$/.exec(pathname)?.groups?.ticket;
  if (!ticket) return null;
  const q = new URLSearchParams(hash.slice(1));
  return {
    from: q.get('from')?.trim() ?? '',
    cluster: q.get('cluster')?.trim() ?? '',
    role: roles.get(q.get('role') ?? '') ?? '',
    openUrl: `handline://join/${ticket}${hash}`,
  };
}
