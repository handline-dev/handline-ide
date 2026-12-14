// A person invite link (https://handline.dev/join/<ticket>#from=&cluster=&as=), as hlclient.ReadInvite reads it: the shell signs in with
// its account server and gives the invited cluster an engine home of its own, named by the ticket so a sheet closed after the sign-in
// finds that home again.
import crypto from 'node:crypto';

/** Handline's own account server, for an invite that names none (accountsrv.Production). */
const PRODUCTION = 'https://api.handline.dev';

export interface Invite {
  ticket: string;
  /** The account server to sign in at. */
  server: string;
}

/** An account server the browser may be sent to: https, or http on this machine only (a test server). */
const secure = (s: string) => {
  const u = URL.canParse(s) ? new URL(s) : null;
  return u?.protocol === 'https:' || (u?.protocol === 'http:' && ['127.0.0.1', '[::1]', 'localhost'].includes(u.hostname));
};

/** The invite a link is; null for anything else, a pairing link included. */
export function inviteOf(link: string): Invite | null {
  const t = link.trim();
  const u = URL.canParse(t) ? new URL(t) : null;
  if (!u || !/^https?:$/.test(u.protocol)) return null;
  const ticket = /^\/join\/(?<ticket>[^/]+)$/.exec(u.pathname)?.groups?.ticket;
  if (!ticket) return null;
  const as = new URLSearchParams(u.hash.slice(1)).get('as');
  if (as && !secure(as)) return null;
  return { ticket, server: as || PRODUCTION };
}

/** Where the own master signs in, as the daemon reads it (signin.go accountServer): $HANDLINE_ACCOUNT_SERVER, else Handline's own. */
export const ownServer = (env: string | undefined): string => (env && secure(env) ? env : PRODUCTION);

/** The cluster id an invite's engine home and kept entry take. */
export const inviteId = (i: Invite): string => crypto.createHash('sha256').update(i.ticket).digest('hex').slice(0, 8);

/** The email `hl device join <invite> --sign-in-only` printed; '' when it printed none. */
export const signedInAs = (out: string): string => /^signed in as (?<email>\S+)$/m.exec(out)?.groups?.email ?? '';
