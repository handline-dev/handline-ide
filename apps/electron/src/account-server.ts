// The account server used for the own master's browser sign-in.
import { isLoopbackHost } from '@handline/client';

/** Handline's own account server (accountsrv.Production). */
const PRODUCTION = 'https://api.handline.dev';

/** An account server the browser may be sent to: https, or http on this machine only (a test server). */
const secure = (s: string) => {
  const u = URL.canParse(s) ? new URL(s) : null;
  return u?.protocol === 'https:' || (u?.protocol === 'http:' && isLoopbackHost(u.hostname));
};

/** Where the own master signs in, as the daemon reads it (signin.go accountServer): $HANDLINE_ACCOUNT_SERVER, else Handline's own. */
export const ownServer = (env: string | undefined): string => (env && secure(env) ? env : PRODUCTION);
