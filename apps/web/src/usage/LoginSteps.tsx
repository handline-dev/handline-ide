// Every login in one window (LoginWindow.tsx), wherever it is asked for: Claude's, Codex's and GitHub's, from the page it opens to its end.
import { useKept } from '@handline/app-react';
import { useAccounts, useGithub, useLoginStart, useRead, useWrite, type LoginAim } from '@handline/app-data';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useMachines, useOnMaster } from '#src/connection/PlaceWord.tsx';
import { vendorOf } from '#src/onboarding/vendors.tsx';
import { openModal, pressedScope, type Close } from '#src/ui/modal.tsx';
import { LoginWindow, type ModalSize } from '#src/usage/LoginWindow.tsx';
import { failureFor, loginEnded } from '#src/usage/loginFailure.ts';
import { PlacementAsk } from '#src/usage/Placement.tsx';

type Started = { url: string; login_id: string; action?: { id: number }; device_code?: string; browser_opened?: boolean };

/** `machine`: the node the login runs on, the daemon's own when left out; the title names it when it is another device. `go`: the blue
 *  button's words when more follows the login. `count`: which of several logins it is, "1 of 2". */
type AccountLogin = {
  /** Drawn as a page of a stepped modal (the connect modal), its Back going to the page before. */
  back?: () => void;
  account: string;
  vendor: string;
  started: Started;
  machine?: string;
  go?: { label: string; icon: ReactNode };
  count?: string;
  size?: ModalSize;
};

/** How a login's steps ended; `failed` is the daemon's reason. */
export type LoginEnd = 'done' | 'cancelled' | { failed: string };

/** Opens a started login's page, unless the tool has opened its own: it does on the daemon's machine, and that page ends the login by itself. */
function useOpenPage() {
  const here = useOnMaster();
  return (started: Started) => {
    if (!(here && started.browser_opened)) window.open(started.url, '_blank', 'noopener,noreferrer');
  };
}

/** The window of an AI account's login that account.login started: it closes once the login ends. Resolves whether it was logged in. */
export function useAccountSteps() {
  const openPage = useOpenPage();
  return async (login: AccountLogin, scope?: string): Promise<boolean> => {
    openPage(login.started);
    let done = false;
    await openModal<true>((close) => <AccountSteps {...login} close={close} onDone={() => (done = true)} />, { scope });
    return done;
  };
}

/** A login in a window of its own, from its start; `go` as AccountLogin's, `opened` called as the window opens. Resolves whether it was logged in; a refused start is told by
 * its write. */
export function useLoginWindow() {
  const { start, busy } = useLoginStart();
  const openSteps = useAccountSteps();
  const open = async (aim: LoginAim, { go, opened }: { go?: AccountLogin['go']; opened?: () => void } = {}): Promise<boolean> => {
    const scope = pressedScope();
    try {
      const { account, started } = await start(aim);
      opened?.();
      return await openSteps({ account, vendor: aim.vendor, started, machine: aim.machine, go }, scope);
    } catch {
      return false;
    }
  };
  return { open, busy };
}

type InPlace = Pick<AccountLogin, 'go' | 'count' | 'size'>;

/** Logins inside a window that is already open, one after another: `steps` is drawn in place of the window's own frame while there is
 * one. It stays, turning, once its login is done, until the next run or `hide`. `begin` starts a series; a dismissal ends it, also between
 * two logins: `stopped` says so, and a later run of it ends at once. Closed on a failed login, the run ends with its reason. */
export function useLoginSteps() {
  const { start } = useLoginStart();
  const openPage = useOpenPage();
  const [shown, setShown] = useState<{
    login: AccountLogin;
    onDone: () => void;
    onFailed: (reason?: string) => void;
    end: (e: 'done' | 'cancelled') => void;
  } | null>(null);
  const cancelStarted = useWrite('action.cancel', undefined, { inline: true });
  const stop = useRef(false);
  const stopped = () => stop.current;
  const run = async (aim: LoginAim, look: InPlace): Promise<{ account: string; end: LoginEnd }> => {
    const { account, started } = await start(aim);
    if (stopped()) {
      if (started.action) cancelStarted.mutate({ id: started.action.id });
      return { account, end: 'cancelled' };
    }
    openPage(started);
    const end = await new Promise<LoginEnd>((resolve) => {
      let done = false;
      let ended = false;
      let failed: string | undefined;
      setShown({
        login: { account, vendor: aim.vendor, started, machine: aim.machine, ...look },
        onDone: () => (done = true),
        onFailed: (reason) => (failed = reason),
        end: (e) => {
          if (e === 'cancelled' && failed !== undefined) return resolve({ failed });
          // Dismissed over the question a done login asks: the login stays done. Once more, it ends the series.
          const asked = done && !ended;
          if (e === 'cancelled' && !asked) {
            stop.current = true;
            setShown(null);
          }
          ended = true;
          resolve(e === 'cancelled' && asked ? 'done' : e);
        },
      });
    });
    return { account, end };
  };
  const steps = shown && (
    <AccountSteps
      key={shown.login.started.login_id}
      {...shown.login}
      close={(done) => shown.end(done ? 'done' : 'cancelled')}
      onDone={shown.onDone}
      onFailed={shown.onFailed}
    />
  );
  const begin = () => void (stop.current = false);
  return { steps, run, begin, stopped, hide: () => setShown(null), cancel: shown && (() => shown.end('cancelled')) };
}

/** The window of a GitHub connection that github.connect started: it closes once github.list says the login ended. */
export function useGithubSteps() {
  const openPage = useOpenPage();
  return ({ started, machine, scope }: { started: Started; machine?: string; scope?: string }) => {
    openPage(started);
    void openModal<true>((close) => <GithubSteps started={started} machine={machine} close={close} />, { scope });
  };
}

/** What is read of the login a window shows, by its id. A failed one is kept: a refused new start, or one in another window, puts its own id
 * on the row, and the old login must not look alive again. */
function useOwnLogin<T extends { login_id: string; state: string }>({ login_id }: Started, read?: T): T | undefined {
  const [failed, setFailed] = useState<T>();
  if (failed?.login_id === login_id) return failed;
  const own = read?.login_id === login_id ? read : undefined;
  if (own?.state === 'failed') setFailed(own);
  return own;
}

type EndState = 'waiting' | 'code_sent' | 'done' | 'failed' | 'cancelled' | undefined;

/** Closes the dialog once the login is done or cancelled (then with no value); a failed one stays, to say why. Closed while the login runs, it ends the login.
 * `stay`: a done login that leaves the dialog open, for the placement ask. */
function useLoginEnd(state: EndState, close: Close<true>, { cancel, stay = false }: { cancel: () => void; stay?: boolean }) {
  const now = useRef({ state, cancel });
  useEffect(() => {
    now.current = { state, cancel };
  });
  useEffect(
    () => () => {
      const { state: last, cancel: end } = now.current;
      if (last !== 'done' && last !== 'failed' && last !== 'cancelled') end();
    },
    [],
  );
  useEffect(() => {
    if (state === 'done' && !stay) close(true);
    if (state === 'cancelled') close();
  }, [state, close, stay]);
}

/** ` on <device>` for a login that runs on another device than the app; nothing on the app's own. */
export function useOnDevice(machine?: string): string {
  const machines = useMachines();
  const nodes = useRead('node.status', {}).data?.nodes;
  const at = nodes?.find((n) => (machine ? n.id === machine : n.self));
  return at && !machines.self(at.id) ? ` on ${at.name}` : '';
}

/** The login a window shows, and a new one in its place once it failed. One that starts after the window closed is ended at once. */
function useRestart(first: Started, { start, cancel }: { start: () => Promise<Started>; cancel: (started: Started) => void }) {
  const [started, setStarted] = useState(first);
  const [busy, setBusy] = useState(false);
  const openPage = useOpenPage();
  const closed = useRef(false);
  useEffect(() => {
    closed.current = false;
    return () => void (closed.current = true);
  }, []);
  const again = async () => {
    setBusy(true);
    try {
      const next = await start();
      if (closed.current) return cancel(next);
      openPage(next);
      setStarted(next);
    } catch {
      // The write has told the refusal; the failed login stays shown.
    } finally {
      setBusy(false);
    }
  };
  return { started, again: { busy, start: () => void again() } };
}

/** `onDone` hears of the login before the window closes, the placement ask included. `onFailed`: hears why it failed, and nothing once a new one runs. */
export function AccountSteps({
  back,
  account,
  vendor,
  started: first,
  machine,
  go,
  count,
  size,
  close,
  onDone,
  onFailed,
}: AccountLogin & { close: Close<true>; onDone?: () => void; onFailed?: (reason?: string) => void }) {
  const sendCode = useWrite('account.login_code', account, { inline: true });
  const cancel = useWrite('action.cancel', account, { inline: true });
  const start = useWrite('account.login', account);
  const restart = async () => {
    const next = await start.mutateAsync({ account, machine });
    sendCode.reset();
    return next;
  };
  const { started, again } = useRestart(first, {
    start: restart,
    cancel: (next) => next.action && cancel.mutate({ id: next.action.id }),
  });
  const here = useOnMaster();
  const row = useAccounts().data?.accounts.find((x) => x.name === account);
  const title = `Connect ${vendorOf(vendor).name}${useOnDevice(machine)}`;
  const login = useOwnLogin(started, row?.login ?? undefined);
  // Asked once the login ends, while the account's person has no placement of their own; kept up until they answer.
  const [asking, setAsking] = useState(false);
  const ask = asking || (login?.state === 'done' && !!row?.placement_ask);
  if (ask && !asking) setAsking(true);
  useLoginEnd(login?.state, close, { cancel: () => started.action && cancel.mutate({ id: started.action.id }), stay: ask });
  const end = useRef({ onDone, onFailed });
  useEffect(() => {
    end.current = { onDone, onFailed };
  });
  const failed = login?.state === 'failed';
  const reason = failed ? (login.reason ?? '') : undefined;
  useEffect(() => {
    if (login?.state === 'done') end.current.onDone?.();
  }, [login?.state]);
  useEffect(() => end.current.onFailed?.(reason), [reason]);
  const device = useRead('node.status', {}).data?.nodes.find((n) => n.id === machine);
  const [code, setCode] = useKept(`login:code:${started.login_id}`, '');
  const ended = loginEnded(sendCode.error);
  useEffect(() => {
    if (ended) setCode('');
  }, [ended, setCode]);
  if (ask) return <PlacementAsk title={title} account={account} close={() => close(true)} embedded={!!back} />;
  const offline = device && !device.online ? device.name : undefined;
  const window = {
    title,
    count,
    size,
    url: started.url,
    who: row?.email ?? undefined,
    offline,
    failed: failed || ended,
    ended,
    again,
    failure: failureFor({ ended, failed, reason, error: sendCode.error }),
    close: () => close(),
    back,
  };
  if (started.device_code) return <LoginWindow {...window} code={started.device_code} />;
  // Done, it stays busy until what follows takes its place.
  const busy = sendCode.isPending || login?.state === 'code_sent' || login?.state === 'done';
  const send = () => {
    // Never while the device is offline: the daemon ends a login whose code it cannot hand over.
    if (code.trim() && !busy && !failed && !offline) sendCode.mutate({ login_id: started.login_id, code: code.trim() });
  };
  const handsBack = here && !!started.browser_opened;
  return <LoginWindow {...window} paste={{ value: code, onChange: setCode, handsBack, label: 'Connect', ...go, busy, send }} />;
}

function GithubSteps({ started: first, machine, close }: { started: Started; machine?: string; close: Close<true> }) {
  const cancel = useWrite('action.cancel', undefined, { inline: true });
  const connect = useWrite('github.connect');
  const { started, again } = useRestart(first, {
    start: () => connect.mutateAsync(machine ? { machine } : {}),
    cancel: (next) => next.action && cancel.mutate({ id: next.action.id }),
  });
  const login = useOwnLogin(started, useGithub().data?.login ?? undefined);
  useLoginEnd(login?.state, close, { cancel: () => started.action && cancel.mutate({ id: started.action.id }) });
  const failed = login?.state === 'failed';
  return (
    <LoginWindow
      title={`Connect GitHub${useOnDevice(machine)}`}
      url={started.url}
      failed={failed}
      failure={failureFor({ ended: false, failed, reason: login?.reason, error: undefined })}
      again={again}
      close={() => close()}
      code={started.device_code ?? ''}
    />
  );
}
