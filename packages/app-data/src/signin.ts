// The master's sign-in at the account server, which a device on another network needs: Connect a device asks for it once. Sign in starts a
// device code, opens its page in the browser (Google or GitHub there), and follows signin.status until the person approves it.
import { useStore } from '@handline/app-react';
import type { Methods } from '@handline/client';
import { useEffect, useRef, useState } from 'react';
import { why } from '#src/errors.ts';
import { useWrite } from '#src/write.ts';

type Pending = { user_code: string; verify_url: string; expires_at: string };
/** signin.status as the contract says it; its pending's fields are described, not typed, in the generated types. */
type Status = Omit<Methods['signin.status']['result'], 'pending' | 'error'> & { pending: Pending | null; error: string | null };
const statusOf = (r: Methods['signin.status']['result']): Status => r as Status;
export type SignInState = 'checking' | 'out' | 'waiting' | 'in';

const WAIT_S = 60;

const stateOf = (s: Status | null): SignInState => (!s ? 'checking' : s.signed_in ? 'in' : s.pending ? 'waiting' : 'out');

export function useSignIn() {
  const store = useStore();
  const start = useWrite('signin.start');
  const [status, setStatus] = useState<Status | null>(null);
  const [error, setError] = useState<string | null>(null);
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    store.client.call('signin.status', {}).then(
      (s) => alive.current && setStatus(statusOf(s)),
      // A daemon that cannot answer (an older one) leaves the link as it was.
      () => alive.current && setStatus({ signed_in: true, email: null, owner: false, pending: null, error: null }),
    );
    return () => {
      alive.current = false;
    };
  }, [store]);

  const busy = useRef(false);
  const follow = async (until: number) => {
    while (Date.now() < until) {
      const s = statusOf(await store.client.call('signin.status', { wait_s: WAIT_S }));
      if (!alive.current) return;
      setStatus(s);
      if (!s.pending) {
        if (!s.signed_in) setError(s.error ?? 'Sign-in did not finish');
        return;
      }
    }
    if (alive.current) setError('The sign-in code expired');
  };

  const signIn = async () => {
    if (busy.current) return;
    busy.current = true;
    setError(null);
    try {
      const s = statusOf(await start.mutateAsync({}));
      if (!alive.current) return;
      setStatus(s);
      if (s.pending) {
        window.open(s.pending.verify_url, '_blank', 'noopener,noreferrer');
        await follow(Date.parse(s.pending.expires_at) || Date.now() + 15 * 60_000);
      }
    } catch (e) {
      if (alive.current) setError(why(e));
    } finally {
      busy.current = false;
    }
  };

  return { state: stateOf(status), code: status?.pending?.user_code ?? null, url: status?.pending?.verify_url ?? null, error, signIn };
}
