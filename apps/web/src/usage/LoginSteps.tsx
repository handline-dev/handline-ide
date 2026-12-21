// Every login in one dialog of two numbered steps: open the login page, then paste its code (Claude) or type the shown code there (Codex,
// GitHub).
import { useKept } from '@handline/app-react';
import { toolName, useAccounts, useGithub, useLoginStart, useRead, useWrite, why, type LoginAim } from '@handline/app-data';
import { Check, ExternalLink, TriangleAlert } from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { CopyButton } from '#src/chat/MessageActions.tsx';
import { useMachines } from '#src/connection/PlaceWord.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { PlacementAsk } from '#src/usage/Placement.tsx';

type ModalSize = Parameters<typeof ModalFrame>[0]['size'];
type Started = { url: string; login_id: string; device_code?: string };

export const addTitle = (vendor: string) => `Add your ${toolName(vendor)} account`;

/** `adding`: the title when the account is new; one that exists is named in it. `machine`: the node the login runs on, the daemon's own
 *  when left out; the title names it when it is another device. `go`: the blue button's words when more follows the login. `count`: which
 *  of several logins it is, "1 of 2". */
type AccountLogin = {
  account: string;
  started: Started;
  adding?: string;
  machine?: string;
  go?: { label: string; icon: ReactNode };
  count?: string;
  size?: ModalSize;
};

/** How a login's steps ended; `failed` is the daemon's reason. */
export type LoginEnd = 'done' | 'cancelled' | { failed: string };

const openPage = (url: string) => void window.open(url, '_blank', 'noopener,noreferrer');

/** An AI account's login, started with account.login: the dialog closes once the login ends. Resolves whether it was logged in. */
export async function openAccountSteps(login: AccountLogin): Promise<boolean> {
  openPage(login.started.url);
  let done = false;
  await openModal<true>((close) => <AccountSteps {...login} close={close} onDone={() => (done = true)} />);
  return done;
}

/** A login in a window of its own, from its start; `go` as AccountLogin's, `opened` called as the window opens. Resolves whether it was logged in; a refused start is told by
 * its write. */
export function useLoginWindow() {
  const { start, busy } = useLoginStart();
  const open = async (aim: LoginAim, { go, opened }: { go?: AccountLogin['go']; opened?: () => void } = {}): Promise<boolean> => {
    try {
      const { account, started, added } = await start(aim);
      opened?.();
      return await openAccountSteps({ account, started, adding: added ? addTitle(aim.vendor) : undefined, machine: aim.machine, go });
    } catch {
      return false;
    }
  };
  return { open, busy };
}

type InPlace = Pick<AccountLogin, 'go' | 'count' | 'size'>;

/** Logins inside a window that is already open, one after another: `steps` is drawn in place of the window's own frame while there is
 * one. It stays, turning, once its login is done, until the next run or `hide`. `begin` starts a series; a dismissal ends it, also between
 * two logins: `stopped` says so, and a later run of it ends at once. */
export function useLoginSteps() {
  const { start } = useLoginStart();
  const [shown, setShown] = useState<{ login: AccountLogin; onDone: () => void; end: (e: LoginEnd) => void } | null>(null);
  const cancelStarted = useWrite('account.login_cancel');
  const stop = useRef(false);
  const stopped = () => stop.current;
  const run = async (aim: LoginAim, look: InPlace): Promise<{ account: string; end: LoginEnd }> => {
    const { account, started, added } = await start(aim);
    if (stopped()) {
      cancelStarted.mutate({ login_id: started.login_id });
      return { account, end: 'cancelled' };
    }
    openPage(started.url);
    const end = await new Promise<LoginEnd>((resolve) => {
      let done = false;
      let ended = false;
      setShown({
        login: { account, started, machine: aim.machine, adding: added ? addTitle(aim.vendor) : undefined, ...look },
        onDone: () => (done = true),
        end: (e) => {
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
      onFailed={(failed) => shown.end({ failed })}
    />
  );
  const begin = () => void (stop.current = false);
  return { steps, run, begin, stopped, hide: () => setShown(null), cancel: shown && (() => shown.end('cancelled')) };
}

/** A GitHub connection, started with github.connect: the dialog closes once github.list says the login ended. */
export function openGithubSteps({ started, machine }: { started: Started; machine?: string }) {
  openPage(started.url);
  void openModal<true>((close) => <GithubSteps started={started} machine={machine} close={close} />);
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
function useOnDevice(machine?: string): string {
  const machines = useMachines();
  const nodes = useRead('node.status', {}).data?.nodes;
  const at = nodes?.find((n) => (machine ? n.id === machine : n.self));
  return at && !machines.self(at.id) ? ` on ${at.name}` : '';
}

/** `onDone` hears of the login before the dialog closes, the placement ask included. `onFailed`: takes a failure, which else stays shown. */
function AccountSteps({
  account,
  started,
  adding,
  machine,
  go,
  count,
  size,
  close,
  onDone,
  onFailed,
}: AccountLogin & { close: Close<true>; onDone?: () => void; onFailed?: (reason: string) => void }) {
  const sendCode = useWrite('account.login_code', account);
  const cancel = useWrite('account.login_cancel', account);
  const added = useAccounts().data?.accounts.find((x) => x.name === account);
  const title = (adding ?? `Log in to ${added?.label ?? account}`) + useOnDevice(machine);
  const row = added?.login;
  const login = row?.login_id === started.login_id ? row : undefined;
  // Asked once the login ends, while the account's person has no placement of their own; kept up until they answer.
  const [asking, setAsking] = useState(false);
  const ask = asking || (login?.state === 'done' && !!added?.placement_ask);
  if (ask && !asking) setAsking(true);
  useLoginEnd(login?.state, close, { cancel: () => cancel.mutate({ login_id: started.login_id }), stay: ask });
  const end = useRef({ onDone, onFailed });
  useEffect(() => {
    end.current = { onDone, onFailed };
  });
  useEffect(() => {
    if (login?.state === 'done') end.current.onDone?.();
    if (login?.state === 'failed') end.current.onFailed?.(login.reason ?? '');
  }, [login?.state, login?.reason]);
  const device = useRead('node.status', {}).data?.nodes.find((n) => n.id === machine);
  const [code, setCode] = useKept(`login:code:${started.login_id}`, '');
  if (ask) return <PlacementAsk title={title} account={account} close={() => close(true)} />;
  const failed = login?.state === 'failed';
  const error = failed ? `Login failed: ${login.reason ?? ''}` : why(sendCode.error);
  const offline = device && !device.online ? device.name : undefined;
  const steps = { title, count, size, url: started.url, email: added?.email, close, error, failed, offline };
  if (started.device_code)
    return (
      <Steps {...steps}>
        <Shown code={started.device_code} />
      </Steps>
    );
  // Done, it stays busy until what follows takes its place.
  const busy = sendCode.isPending || login?.state === 'code_sent' || login?.state === 'done';
  const submit = () => {
    // Never while the device is offline: the daemon ends a login whose code it cannot hand over.
    if (code.trim() && !busy && !failed && !offline) sendCode.mutate({ login_id: started.login_id, code: code.trim() });
  };
  return (
    <Steps
      {...steps}
      send={{ label: adding ? 'Add account' : 'Log in', ...go, busy, disabled: !code.trim() || !!offline, onClick: submit }}
    >
      <Input
        autoFocus
        aria-label="Code"
        autoComplete="off"
        value={code}
        disabled={busy || failed || !!offline}
        onChange={(e) => setCode(e.target.value)}
        onKeyDown={(e) => e.key === 'Enter' && submit()}
      />
    </Steps>
  );
}

function GithubSteps({ started, machine, close }: { started: Started; machine?: string; close: Close<true> }) {
  const title = `Add your GitHub account${useOnDevice(machine)}`;
  const cancel = useWrite('github.connect_cancel');
  const row = useGithub().data?.login;
  const login = row?.login_id === started.login_id ? row : undefined;
  useLoginEnd(login?.state, close, { cancel: () => cancel.mutate({ login_id: started.login_id }) });
  const failed = login?.state === 'failed';
  return (
    <Steps title={title} url={started.url} close={close} error={failed ? `Login failed: ${login.reason ?? ''}` : undefined} failed={failed}>
      <Shown code={started.device_code ?? ''} />
    </Steps>
  );
}

function Shown({ code }: { code: string }) {
  return (
    <div className="flex items-center gap-2">
      <output className="select-all font-mono text-lg tracking-widest text-fg">{code}</output>
      <CopyButton text={code} name="the code" />
    </div>
  );
}

/** `send`: sends the pasted code; without it the code shown here is typed on the page, and there is only the login to wait for. A failed
 *  login leaves nothing to do but close. */
function Steps({
  title,
  count,
  size = 'sm',
  offline,
  url,
  email,
  close,
  error,
  failed,
  send,
  children,
}: {
  title: string;
  count?: string;
  size?: ModalSize;
  /** The device's name while it is offline: the login waits for it. */
  offline?: string;
  url: string;
  email?: string | null;
  close: Close<true>;
  error?: string;
  failed: boolean;
  send?: { label: string; icon?: ReactNode; disabled: boolean; busy: boolean; onClick: () => void };
  children: ReactNode;
}) {
  return (
    <ModalFrame
      title={
        count ? (
          <span className="flex items-baseline gap-3">
            <span className="min-w-0 flex-1">{title}</span>
            <span className="shrink-0 text-sm font-normal text-muted tabular-nums">{count}</span>
          </span>
        ) : (
          title
        )
      }
      size={size}
      footer={
        failed ? (
          <Button onClick={() => close()}>Close</Button>
        ) : (
          <>
            {!send && (
              <span role="status" className="mr-auto flex items-center gap-2 text-sm text-muted">
                <Spinner />
                Waiting for login
              </span>
            )}
            <Button onClick={() => close()}>Cancel</Button>
            {send && (
              <Button variant="primary" icon={send.icon ?? <Check />} disabled={send.disabled} busy={send.busy} onClick={send.onClick}>
                {send.label}
              </Button>
            )}
          </>
        )
      }
    >
      <ol className="flex flex-col gap-4">
        <Step n={1} label="Open the login page">
          <div className="flex flex-wrap items-center gap-x-3 text-sm">
            <a className="inline-flex items-center gap-1.5 text-accent" href={url} target="_blank" rel="noreferrer">
              <ExternalLink size={14} />
              {new URL(url).host}
            </a>
            {email && <span className="min-w-0 wrap-anywhere text-muted">{email}</span>}
          </div>
        </Step>
        <Step n={2} label={send ? 'Paste the code from the page' : 'Enter this code on the page'}>
          {children}
          {offline && !failed && (
            <p role="status" className="flex items-center gap-1.5 text-sm text-warning">
              <TriangleAlert size={14} className="shrink-0" aria-hidden />
              {offline} is offline
            </p>
          )}
          {error && <p className="text-sm text-danger">{error}</p>}
        </Step>
      </ol>
    </ModalFrame>
  );
}

function Step({ n, label, children }: { n: number; label: string; children: ReactNode }) {
  return (
    <li className="flex gap-3">
      <span className="flex size-6 shrink-0 items-center justify-center rounded-full border border-border text-xs text-muted">{n}</span>
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <span className="text-sm text-fg">{label}</span>
        {children}
      </div>
    </li>
  );
}
