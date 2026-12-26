// The login a sheet runs: started as the sheet opens, for one account at a time, and ended with the sheet.
import { useEffect, useRef, useState } from 'react';
import { Alert } from 'react-native';
import { useAccounts, useLoginStart, useWrite, why, type LoginNeed } from '@handline/app-data';
import { hush } from '#src/ui/toasts.ts';

type Run = { account: string; id: string; action?: number; url: string; code?: string };

/** `close` shuts the sheet: once the login is done, cancelled elsewhere, or given up after a failure. */
export function useLogin({ vendor, machine, accounts }: LoginNeed, close: () => void) {
  const { start } = useLoginStart();
  const cancel = useWrite('action.cancel');
  const sending = useWrite('account.login_code');
  const [account, setAccount] = useState(accounts.at(0));
  const [run, setRun] = useState<Run>();
  const login = useAccounts().data?.accounts.find((a) => a.name === run?.account)?.login;
  const state = run && login?.login_id === run.id ? login.state : undefined;
  const reason = login?.reason;

  // The newest start: an earlier one still on its way is ended when its answer comes.
  const turn = useRef(0);
  const gone = useRef(false);
  const begin = async (name: string | undefined) => {
    if (gone.current) return;
    const mine = ++turn.current;
    setAccount(name);
    setRun(undefined);
    let on = name;
    try {
      const { account: ran, started } = await start({ account: name, vendor, machine }, (added) => (on = added));
      if (mine !== turn.current) return started.action && cancel.mutate({ id: started.action.id });
      setAccount(ran);
      // One that ended before its answer came (a lost connection) has no page.
      if (!started.url) return failed('The login ended', ran);
      setRun({ account: ran, id: started.login_id, action: started.action?.id, url: started.url, code: started.device_code });
    } catch (e) {
      if (mine !== turn.current) return;
      hush(); // told here, not in a toast too
      failed(why(e), on);
    }
  };
  const failed = (reason: string, name: string | undefined) =>
    Alert.alert('Login failed', reason.charAt(0).toUpperCase() + reason.slice(1), [
      { text: 'Cancel', style: 'cancel', onPress: () => !gone.current && close() },
      { text: 'Try again', isPreferred: true, onPress: () => void begin(name) },
    ]);
  const running = run && (state === undefined || state === 'waiting' || state === 'code_sent') ? run : undefined;

  const end = () => {
    gone.current = true;
    turn.current++;
    if (running?.action) cancel.mutate({ id: running.action });
  };

  const now = useRef({ begin, failed, close, end: () => {} });
  useEffect(() => {
    now.current = { begin, failed, close, end };
  });
  useEffect(() => {
    gone.current = false;
    void now.current.begin(accounts.at(0));
    return () => now.current.end();
    // the sheet's own account, once
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useEffect(() => {
    if (state === 'done' || state === 'cancelled') now.current.close();
    if (state === 'failed') now.current.failed(reason ?? '', run?.account);
  }, [state, reason, run]);

  return {
    /** The account it is for; none until a new one is added. */
    account,
    /** The page, and the code to type there (Codex); undefined until the device has them. */
    run,
    /** The code is on its way, or taken and being checked. */
    busy: sending.isPending || state === 'code_sent' || state === 'done',
    pick: async (name: string) => {
      if (name === account) return;
      // Let go of first: its end is ours, not one that closes the sheet.
      setAccount(name);
      setRun(undefined);
      if (running?.action) await cancel.mutateAsync({ id: running.action }).catch(() => undefined); // it ended already
      await begin(name);
    },
    /** A code that is not taken fails the login, which says so above; a refused call is told by its write. */
    send: (code: string) => run && sending.mutate({ login_id: run.id, code }),
  };
}
