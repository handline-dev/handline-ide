// A desktop's sign-in with a browser (docs/account-server.md, loopback): one listener on 127.0.0.1 at a random path, the system browser
// sent to the account server's provider page with a random state, and the code it comes back with.
import { randomBytes } from 'node:crypto';
import http from 'node:http';
import type { AddressInfo } from 'node:net';

export type Provider = 'google' | 'github';

const PAGE = (said: string) =>
  `<!doctype html><meta charset="utf-8"><title>Handline</title><body style="font:15px system-ui;margin:3em">${said}</body>`;

/** Signs in at `server` with `provider`: resolves the one-time code, rejects when the person did not sign in or after `waitMs`. */
export function browserSignIn(o: {
  server: string;
  provider: Provider;
  open: (url: string) => Promise<void> | void;
  waitMs?: number;
}): Promise<string> {
  const route = `/${randomBytes(16).toString('hex')}`;
  const state = randomBytes(24).toString('hex');
  return new Promise((resolve, reject) => {
    let timer: NodeJS.Timeout | undefined;
    const end = (err: Error | null, code = '') => {
      clearTimeout(timer);
      srv.close();
      srv.closeAllConnections();
      if (err) reject(err);
      else resolve(code);
    };
    const srv = http.createServer((req, res) => {
      const u = new URL(req.url ?? '/', 'http://127.0.0.1');
      if (u.pathname !== route || u.searchParams.get('state') !== state) {
        res.writeHead(404).end();
        return;
      }
      const code = u.searchParams.get('code');
      res.writeHead(200, { 'content-type': 'text/html; charset=utf-8', connection: 'close' });
      res.end(PAGE(code ? 'Signed in' : 'Not signed in'));
      end(code ? null : new Error('Not signed in'), code ?? '');
    });
    srv.on('error', (e) => end(e));
    srv.listen(0, '127.0.0.1', () => {
      const back = `http://127.0.0.1:${(srv.address() as AddressInfo).port}${route}`;
      const q = new URLSearchParams({ redirect_uri: back, state });
      timer = setTimeout(() => end(new Error('Sign-in timed out')), o.waitMs ?? WAIT_MS);
      Promise.resolve(o.open(`${o.server.replace(/\/+$/, '')}/v1/signin/${o.provider}?${q.toString()}`)).catch((e: unknown) =>
        end(e instanceof Error ? e : new Error(String(e))),
      );
    });
  });
}

/** How long a sign-in waits for the browser: the person may pick an account or sign in to the provider first. */
const WAIT_MS = 5 * 60_000;
