import { useSetOne } from '#src/settings/data/setOne.ts';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { AccountHistory } from '#src/usage/AccountHistory.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
// Settings > Accounts: one card per account, its row Usage's, opened in place; several stay open and which is kept.
import { ClaudeNotice } from '#src/settings/AiLogin.tsx';
import { AccountFacts } from '#src/usage/AccountFacts.tsx';
import { removeAccount, renameAccount } from '#src/usage/AccountParts.tsx';
import { AccountEmail } from '#src/usage/AccountEmail.tsx';
import type { Account } from '@handline/client';
import { loginRunning } from '@handline/app-core/usage';
import { olderCall, useAccounts, useAccountUsage, useSettings, useWrite, why } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { Check, ChevronRight, Pause, Play, Plus, Trash2 } from 'lucide-react';
import { useEffect, useRef, useState, type MouseEvent } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { Page } from '#src/ui/Page.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { usePersisted } from '#src/persist/kv.ts';
import { RowsLoading } from '#src/usage/UsageViews.tsx';
import { Refs } from '#src/ui/refs.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

/** Whether the daemon places and moves agents across the accounts (auto, the default) or leaves them where the person put them, waiting
 * at a wall for its reset (manual): the daemon's account_split setting. */
function SplitSetting() {
  const settings = useSettings();
  const save = useSetOne();
  const manual = (settings.data?.values as Record<string, unknown> | undefined)?.account_split === 'manual';
  return (
    <AutoSwitch
      name="Split work across accounts"
      manual={manual}
      ready={settings.isSuccess}
      save={save}
      pick={(v) => save.set('account_split', v)}
    />
  );
}

/** A setting of two choices, Auto and Manual, as a switch that is on for Auto. */
function AutoSwitch({
  name,
  manual,
  ready,
  save,
  pick,
}: {
  name: string;
  manual: boolean;
  ready: boolean;
  save: { isPending: boolean; error: unknown };
  pick: (v: 'auto' | 'manual') => void;
}) {
  return (
    <section className="flex items-center justify-between gap-6 px-4 py-3">
      <div className="min-w-0">
        <h3 className="text-sm text-fg">{name}</h3>
        {!!save.error && (
          <p className="text-xs text-danger" role="alert">
            {why(save.error)}
          </p>
        )}
      </div>
      <Toggle label={name} on={!manual} disabled={!ready || save.isPending} onChange={(on) => pick(on ? 'auto' : 'manual')} />
    </section>
  );
}

/** `focus`: an account whose card opens and scrolls into view. */
export function AccountsTab({ focus }: { focus?: string }) {
  const q = useAccounts();
  const accounts = q.data?.accounts ?? [];
  const plans = new Map((useAccountUsage().data?.accounts ?? []).map((u) => [u.name, u.plan]));
  const [open, setOpen] = usePersisted<string[]>('settings:accounts:open', []);
  // An account just added: its login starts on its own.
  const [fresh, setFresh] = useState<string | null>(null);
  const found = focus !== undefined && accounts.some((a) => a.name === focus);
  useEffect(() => {
    if (!found) return;
    setOpen((o) => (o.includes(focus) ? o : [...o, focus]));
    document.querySelector(`[data-account="${CSS.escape(focus)}"]`)?.scrollIntoView({ block: 'center' });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once per link
  }, [found, focus]);
  const toggle = (name: string) => setOpen((o) => (o.includes(name) ? o.filter((x) => x !== name) : [...o, name]));
  const openAdded = (n: string) => {
    setOpen((o) => (o.includes(n) ? o : [...o, n]));
    setFresh(n);
  };
  return (
    <ScrollFade keep="accounts" className="min-h-0 flex-1">
      <Page>
        <div className="flex flex-col gap-4 pb-8 pt-3">
          <div className="flex items-end justify-between gap-4">
            <h1 className="text-xl font-semibold text-fg">Accounts</h1>
            <ClaudeNotice />
            <span className="flex-1" />
            <AddAccount names={accounts.map((a) => a.name)} onAdded={openAdded} />
          </div>
          <div className="flex flex-col border-t border-border">
            {q.isPending && <RowsLoading rows={6} />}
            {q.isError && <LoadFailed what="Accounts" retry={q.refetch} error={q.error} busy={q.isFetching} />}
            {accounts.map((a) => (
              <Card
                key={a.name}
                account={a}
                plan={plans.get(a.name)}
                open={open.includes(a.name)}
                toggle={() => toggle(a.name)}
                autoLogin={fresh === a.name}
                onStarted={() => setFresh(null)}
              />
            ))}
            <div className="border-b border-border">
              <SplitSetting />
            </div>
          </div>
        </div>
      </Page>
    </ScrollFade>
  );
}

/** One click adds an account under a free name and starts its login. */
function AddAccount({ names, onAdded }: { names: string[]; onAdded: (name: string) => void }) {
  const add = useWrite('account.add', 'new');
  const free = () => {
    let n = names.length + 1;
    while (names.includes(`account-${n}`)) n++;
    return `account-${n}`;
  };
  const addAccount = () => {
    const name = free();
    add.mutate({ account: name }, { onSuccess: () => onAdded(name) });
  };
  return (
    <div className="flex flex-col items-end gap-1">
      <Button variant="primary" icon={<Plus />} disabled={add.isPending} onClick={addAccount}>
        Add account
      </Button>
      {!!add.error && (
        <span className="text-xs text-danger">
          <Refs text={why(add.error)} />
        </span>
      )}
    </div>
  );
}

/** One account: the row (a button that opens it, or Log in when it is logged out), and opened, its Login row and the bottom row. */
function Card({
  account: a,
  plan,
  open,
  toggle,
  autoLogin,
  onStarted,
}: {
  account: Account;
  plan?: string | null;
  open: boolean;
  toggle: () => void;
  autoLogin: boolean;
  onStarted: () => void;
}) {
  const out = a.login_state === 'needs_login';
  const keep = useKeepPlace(open);
  const toggleAccount = (e: MouseEvent<HTMLButtonElement>) => {
    e.stopPropagation();
    toggle();
  };
  return (
    <section data-account={a.name} className="border-b border-border">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 pr-4 hover:bg-hover/30">
        {/* A click anywhere on the row opens it; the chevron is its button, so the pencil and the agents inside stay buttons of their own. */}
        <div
          onClick={toggle}
          className={`flex min-w-0 cursor-default items-center gap-3 p-4 text-left ${out ? 'pr-1' : '@container flex-1'}`}
        >
          <button
            type="button"
            {...keep}
            aria-expanded={open}
            aria-label={`${open ? 'Close' : 'Open'} ${a.label}`}
            onClick={toggleAccount}
            className="shrink-0 text-muted"
          >
            <ChevronRight size={16} className={`transition-transform ${open ? 'rotate-90' : ''}`} />
          </button>
          <AccountFacts account={a} plan={plan} bars={!out} onRename={() => void renameAccount(a)} />
        </div>
        {out && <Login account={a} autoStart={autoLogin} onStarted={onStarted} />}
      </div>
      <Unfold open={open} className="flex flex-col gap-2 px-4 pb-4 pl-11">
        <AccountActions account={a} out={out} />
      </Unfold>
    </section>
  );
}

/** One account's own settings, the same in Settings and over Usage (accountModal): its login, Rename, Pause or Resume, and Remove at the right, which asks for the name typed in a modal. */
export function AccountActions({ account: a, out }: { account: Account; out: boolean }) {
  const save = useSetOne(a.name);
  const hello = useHello();
  // A failure is a toast; one an older build lacks was already said by the write layer, with Update.
  const togglePaused = () =>
    void save.setAsync('paused', !a.paused, { account: a.name }).catch((e: unknown) => {
      if (!olderCall(e, hello)) toastFailed(a.paused ? "Couldn't resume" : "Couldn't stop", e);
    });
  return (
    <div className="flex flex-col gap-2">
      {!out && <AccountHistory account={a.name} />}
      <div className="flex flex-wrap items-center gap-3">
        {/* The same buttons side by side; Remove alone at the right. Rename is the pencil by the name. */}
        {!out && <Login account={a} bare />}
        <Button
          disabled={save.isPending}
          title={a.paused ? 'New agents may start here again' : 'Agents already here keep working; new ones go to other accounts'}
          onClick={togglePaused}
        >
          {a.paused ? <Play size={13} /> : <Pause size={13} />}
          {a.paused ? 'Resume new agents' : 'Stop new agents'}
        </Button>
        <span className="flex-1" />
        <Button variant="ghost" className="text-danger" onClick={() => void removeAccount(a)}>
          <Trash2 size={13} />
          Remove
        </Button>
      </div>
    </div>
  );
}

const NOT_PAUSED = false;

/** A paused account's own way back, in its row: new agents may start on it again. */
export function ResumeButton({ account: a }: { account: Account }) {
  const save = useSetOne(a.name);
  const hello = useHello();
  const resume = () =>
    void save.setAsync('paused', NOT_PAUSED, { account: a.name }).catch((e: unknown) => {
      if (!olderCall(e, hello)) toastFailed("Couldn't resume", e);
    });
  return (
    <Button busy={save.isPending} icon={<Play size={13} />} onClick={resume}>
      Continue
    </Button>
  );
}

/** Log in by URL and code: account.login starts the vendor's login and gives its URL, which opens in the browser with a modal for the code
 * (account.login_code). The code is never kept. A login another window started can be cancelled here. */
export function Login({
  account: a,
  autoStart,
  onStarted,
  bare,
}: {
  account: Account;
  autoStart?: boolean;
  onStarted?: () => void;
  /** Only the button (an opened row, where the email is already on its first line). */
  bare?: boolean;
}) {
  const login = useWrite('account.login', a.name);
  const cancel = useWrite('account.login_cancel', a.name);
  const startedRef = useRef(false);
  useEffect(() => {
    if (!autoStart || startedRef.current) return;
    startedRef.current = true;
    login.mutate({ account: a.name });
    onStarted?.();
  }, [autoStart, onStarted, login, a.name]);
  // Each login this window starts: its page in the browser, the code in a modal.
  const started = login.data;
  useEffect(() => {
    if (!started?.url) return;
    const { url, login_id } = started;
    window.open(url, '_blank', 'noopener,noreferrer');
    void openModal((close) => <CodeModal name={a.name} loginId={login_id} url={url} close={close} />, {
      dismissible: false,
    });
  }, [started, a.name]);
  const run = loginRunning(a);
  const id = started?.login_id ?? a.login?.login_id ?? '';
  if (run)
    return (
      <p className="flex items-center gap-2 text-sm text-muted">
        <Spinner />
        Logging in
        <Button variant="ghost" disabled={cancel.isPending} onClick={() => cancel.mutate({ login_id: id })}>
          Cancel
        </Button>
      </p>
    );
  return (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      <Button disabled={login.isPending} onClick={() => login.mutate({ account: a.name })}>
        {login.isPending ? 'Starting…' : a.login_state === 'ok' ? 'Log in again' : 'Log in'}
      </Button>
      {!bare && <AccountEmail account={a} before="as" />}
      {a.login?.state === 'failed' && (
        <span className="text-danger">
          Login failed: <Refs text={a.login.reason} />
        </span>
      )}
      {!!login.error && (
        <span className="text-danger">
          <Refs text={why(login.error)} />
        </span>
      )}
    </div>
  );
}

/** The code step of a login: Submit sends the code the login page shows, Cancel ends the login. It closes on its own once the login ends. */
function CodeModal({ name, loginId, url, close }: { name: string; loginId: string; url: string; close: Close<void> }) {
  const sendCode = useWrite('account.login_code', name);
  const cancel = useWrite('account.login_cancel', name);
  const [code, setCode] = useState('');
  const a = useAccounts().data?.accounts.find((x) => x.name === name);
  const ended = a?.login?.login_id === loginId && !loginRunning(a);
  useEffect(() => {
    if (ended) close();
  }, [ended, close]);
  const stop = () => cancel.mutate({ login_id: loginId }, { onSettled: () => close() });
  const submit = () => {
    if (!code.trim()) return;
    sendCode.mutate({ login_id: loginId, code: code.trim() }, { onSuccess: () => close() });
  };
  return (
    <ModalFrame
      title={`Log in to ${a?.label ?? name}`}
      description={
        <>
          Finish in the browser tab that opened{a?.email ? ` as ${a.email}` : ''}, then paste the code it shows here.{' '}
          <a className="text-accent" href={url} target="_blank" rel="noreferrer">
            Open the login page again
          </a>
        </>
      }
      size="sm"
      footer={
        <>
          <Button disabled={cancel.isPending} onClick={stop}>
            Cancel
          </Button>
          <Button variant="primary" icon={<Check />} disabled={!code.trim() || sendCode.isPending} onClick={submit}>
            {sendCode.isPending ? 'Sending…' : 'Submit'}
          </Button>
        </>
      }
    >
      <Field label="Code" error={why(sendCode.error)}>
        <Input
          autoFocus
          autoComplete="off"
          value={code}
          disabled={sendCode.isPending}
          onChange={(e) => setCode(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && submit()}
        />
      </Field>
    </ModalFrame>
  );
}
