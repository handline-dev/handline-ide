// A desktop's sign-in with a browser (docs/account-server.md, loopback): one listener on 127.0.0.1 at a random path, the system browser
// sent to the account server's provider page with a random state and a PKCE challenge, and the code it comes back with.
import { createHash, randomBytes } from 'node:crypto';
import http from 'node:http';
import type { AddressInfo } from 'node:net';

export type Provider = 'google' | 'github';
/** A browser sign-in's one-time code and the PKCE verifier the account server redeems it with. */
export type BrowserCode = { code: string; verifier: string };
/** A browser sign-in's code; `finish` tells the browser, still waiting on the listener, whether redeeming the code signed in. */
export type BrowserSignIn = BrowserCode & { finish: (ok: boolean) => void };
export class BrowserSignInCancelled extends Error {}

let pending: AbortController | undefined;

export function beginBrowserSignIn() {
  if (pending) throw new Error('A browser sign-in is already waiting');
  const controller = new AbortController();
  pending = controller;
  return {
    signal: controller.signal,
    cancel: () => cancelBrowserWait(controller),
    done() {
      if (pending === controller) pending = undefined;
    },
  };
}

export type BrowserSignInWait = ReturnType<typeof beginBrowserSignIn>;

export function browserSignInCancel(): void {
  if (pending) cancelBrowserWait(pending);
}

function cancelBrowserWait(controller: AbortController): void {
  if (pending === controller) controller.abort(new BrowserSignInCancelled('Handline sign-in failed'));
}

/** Signs in at `server` with `provider`: resolves the one-time code and its verifier, rejects when the person did not sign in or after
 * `waitMs`. The browser is sent on to the account server's own Signed in or error page once `finish` is called, or as failed after
 * `finishMs`. */
export async function browserSignIn(
  o: {
    server: string;
    open: (url: string) => Promise<void> | void;
    waitMs?: number;
    finishMs?: number;
    wait?: BrowserSignInWait;
    /** An invite's ticket: the account page shows the team and accepts the invite as part of this sign-in. */
    invite?: string;
  } & ({ provider: Provider } | { device: string }),
): Promise<BrowserSignIn> {
  const wait = o.wait ?? beginBrowserSignIn();
  wait.signal.throwIfAborted();
  const route = `/${randomBytes(16).toString('hex')}`;
  const state = randomBytes(24).toString('hex');
  const verifier = randomBytes(32).toString('base64url');
  const challenge = createHash('sha256').update(verifier).digest('base64url');
  const base = o.server.replace(/\/+$/, '');
  return new Promise((resolve, reject) => {
    let timer: NodeJS.Timeout | undefined;
    let waiting = true;
    const stopWaiting = () => {
      if (!waiting) return false;
      waiting = false;
      wait.done();
      wait.signal.removeEventListener('abort', cancel);
      clearTimeout(timer);
      return true;
    };
    const fail = (err: Error) => {
      if (!stopWaiting()) return;
      srv.close();
      srv.closeAllConnections();
      reject(err);
    };
    const cancel = () => fail(wait.signal.reason as BrowserSignInCancelled);
    let answered = false;
    let codeTaken = false;
    // The browser's request that brought the code, held until the redeem answers; a reload of that tab takes its place.
    let held: http.ServerResponse | null = null;
    const answer = (page: 'done' | 'failed') => {
      if (answered) return;
      answered = true;
      clearTimeout(timer);
      srv.close();
      if (!held || held.destroyed) return srv.closeAllConnections();
      held.writeHead(302, { location: `${base}/v1/signin/${page}`, connection: 'close' }).end(() => srv.closeAllConnections());
    };
    const srv = http.createServer((req, res) => {
      const u = new URL(req.url ?? '/', 'http://127.0.0.1');
      const code = u.searchParams.get('code');
      if (answered || u.pathname !== route || u.searchParams.get('state') !== state || (codeTaken && !code)) {
        res.writeHead(404).end();
        return;
      }
      held = res;
      if (!code) {
        stopWaiting();
        answer('failed');
        const error = u.searchParams.get('error');
        const failed = 'Handline sign-in failed';
        reject(error === 'access_denied' || error === 'cancelled' ? new BrowserSignInCancelled(failed) : new Error(failed));
        return;
      }
      if (codeTaken) return;
      codeTaken = true;
      stopWaiting();
      timer = setTimeout(() => answer('failed'), o.finishMs ?? FINISH_MS);
      resolve({ code, verifier, finish: (ok) => answer(ok ? 'done' : 'failed') });
    });
    srv.on('error', (e) => fail(e));
    wait.signal.addEventListener('abort', cancel);
    srv.listen(0, '127.0.0.1', () => {
      if (!waiting) {
        srv.close();
        return;
      }
      const back = `http://127.0.0.1:${(srv.address() as AddressInfo).port}${route}`;
      const q = new URLSearchParams({ redirect_uri: back, state, code_challenge: challenge, code_challenge_method: 'S256' });
      if ('device' in o) q.set('device', o.device);
      if (o.invite) q.set('invite', o.invite);
      const path = 'provider' in o ? `/v1/signin/${o.provider}` : '/v1/signin';
      timer = setTimeout(() => fail(new Error('Sign-in timed out')), o.waitMs ?? WAIT_MS);
      Promise.resolve()
        .then(() => {
          if (waiting) return o.open(`${base}${path}?${q.toString()}`);
        })
        .catch((e: unknown) => fail(e instanceof Error ? e : new Error(String(e))));
    });
  });
}

/** How long a sign-in waits for the browser: as long as the account server keeps its sign-in session (an hour), so picking an account
 * or a 2-step login never ends on a refused 127.0.0.1 page; past it the app says the sign-in did not finish. */
const WAIT_MS = 60 * 60_000;
/** How long the browser waits on the listener for the code's redeem before it is shown the error page. */
const FINISH_MS = 2 * 60_000;
