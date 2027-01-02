// The master's sign-in at the account server, which a device on another network needs: Connect a device asks for it once. Sign in starts a
// device code, opens its page in the browser (Google or GitHub there), and follows signin.status until the person approves it. Where the
// page has a shell that signs in through the browser itself (`browserCode`), the code it comes back with goes to signin.start instead.
import { useStore } from '@handline/app-react';
import type { Methods } from '@handline/client';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { saidNo, why } from '#src/errors.ts';
import { port } from '#src/port.ts';
import { useData } from '#src/data-context.ts';
import { useRead } from '#src/read.ts';
import { keyOf } from '#src/reads.ts';
import { useWrite, wasSaid } from '#src/write.ts';

type Pending = { user_code: string; verify_url: string; expires_at: string };
/** signin.status as the contract says it; its pending's fields are described, not typed, in the generated types. */
type Status = Omit<Methods['signin.status']['result'], 'pending' | 'error'> & { pending: Pending | null; error: string | null };
const statusOf = (r: Methods['signin.status']['result']): Status => r as Status;
export type SignInState = 'checking' | 'out' | 'waiting' | 'in';

const WAIT_S = 60;

const SIGNED_IN: Status = {
  signed_in: true,
  state: 'signed_in',
  reason: null,
  provider: null,
  email: null,
  owner: false,
  pending: null,
  error: null,
};

/** Whether the sign-in asked for did not happen: a refused one still reads signed_in, and its reason tells. */
const failed = (s: Status) => !s.signed_in || !!s.reason;

const stateOf = (s: Status | null): SignInState => (!s ? 'checking' : s.signed_in ? 'in' : s.pending ? 'waiting' : 'out');

export type Provider = 'google' | 'github';
/** A browser sign-in's one-time code and the PKCE verifier the account server redeems it with; `finish` tells the browser whether
 * redeeming it signed in. */
export type BrowserCode = { code: string; verifier: string; finish?: (ok: boolean) => void };

/** `browserCode` signs in with a provider in the system browser and resolves its one-time code; without it, a device code. */
export function useSignIn(o: { browserCode?: (p: Provider) => Promise<BrowserCode>; cancelBrowser?: () => Promise<unknown> } = {}) {
  const store = useStore();
  // The screen says a failure itself (`error`), so the store does not say it a second time.
  const start = useWrite('signin.start', undefined, { inline: true });
  const cancelCode = useWrite('signin.cancel', undefined, { inline: true });
  const cancelled = useRef(false);
  const qc = useQueryClient();
  const { daemon } = useData();
  const read = useRead('signin.status', {});
  // A daemon that cannot answer (an older one) leaves the link as it was.
  const status: Status | null = read.data ? statusOf(read.data) : saidNo(read) ? SIGNED_IN : null;
  const setStatus = (s: Status) => qc.setQueryData(keyOf(daemon, 'signin.status'), s);
  const [error, setError] = useState<string | null>(null);
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  const busy = useRef(false);
  const [waiting, setWaiting] = useState<Provider | null>(null);
  const follow = async (until: number) => {
    while (Date.now() < until) {
      const s = statusOf(await store.client.call('signin.status', { wait_s: WAIT_S }));
      if (!alive.current) return;
      setStatus(s);
      if (!s.pending) {
        if (failed(s) && !cancelled.current) setError(s.error ?? 'Handline sign-in did not finish');
        return;
      }
    }
    if (alive.current && !cancelled.current) setError('The sign-in code expired');
  };

  const withCode = async (p: Provider, browserCode: (p: Provider) => Promise<BrowserCode>) => {
    setWaiting(p);
    const got = await browserCode(p);
    if (cancelled.current) return got.finish?.(false); // cancelled before the shell had its code to give back
    let signedIn = false;
    try {
      const s = statusOf(await start.mutateAsync({ code: got.code, code_verifier: got.verifier }));
      signedIn = !failed(s);
      if (!alive.current) return;
      setStatus(s);
      if (!signedIn) setError(s.error ?? 'Handline sign-in failed');
    } finally {
      got.finish?.(signedIn);
    }
  };

  const signIn = async (p: Provider = 'google') => {
    if (busy.current) return;
    busy.current = true;
    cancelled.current = false;
    setError(null);
    try {
      if (o.browserCode) return await withCode(p, o.browserCode);
      const s = statusOf(await start.mutateAsync({}));
      if (!alive.current) return;
      setStatus(s);
      if (s.pending) {
        port().openUrl(s.pending.verify_url);
        await follow(Date.parse(s.pending.expires_at) || Date.now() + 15 * 60_000);
      }
    } catch (e) {
      if (cancelled.current || wasSaid(e)) return;
      // With the screen gone there is nobody to say it but the store.
      if (alive.current) setError(why(e));
      else store.reportError('Sign in', e);
    } finally {
      busy.current = false;
      if (alive.current) setWaiting(null);
    }
  };

  /** Ends the wait for the browser: the shell's own sign-in, or the daemon's pending device code; the screen goes back to its buttons. */
  const cancel = async () => {
    if (o.browserCode && !o.cancelBrowser) return;
    cancelled.current = true;
    setWaiting(null);
    try {
      if (o.browserCode) await o.cancelBrowser?.();
      else {
        await cancelCode.mutateAsync({});
        if (status) setStatus({ ...status, pending: null });
      }
    } catch (e) {
      cancelled.current = false;
      if (alive.current) setError(why(e));
    }
  };

  return {
    cancel,
    state: stateOf(status),
    code: status?.pending?.user_code ?? null,
    url: status?.pending?.verify_url ?? null,
    error,
    waiting,
    signIn,
  };
}
