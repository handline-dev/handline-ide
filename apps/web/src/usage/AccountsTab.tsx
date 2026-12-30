/* eslint-disable handline/copy -- the owner-approved Settings design's words */
import { useSetOne } from '#src/settings/data/setOne.ts';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { AccountHistory } from '#src/usage/AccountHistory.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
// Settings > Accounts: one card per account, its row Usage's, opened in place; several stay open and which is kept.
import { ClaudeNotice, CodexNotice } from '#src/settings/AiLogin.tsx';
import { AccountFacts } from '#src/usage/AccountFacts.tsx';
import { removeAccount, renameAccount } from '#src/usage/AccountParts.tsx';
import { DidntLine } from '#src/ui/DidntLine.tsx';
import { AccountEmail } from '#src/usage/AccountEmail.tsx';
import type { Account } from '@handline/client';
import { byTool } from '#src/usage/toolOutlook.ts';
import { loginRunning } from '@handline/app-core/usage';
import { olderCall, useAccounts, useAccountUsage, useWrite } from '@handline/app-data';
import { useHello, useMe } from '@handline/app-react';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { ChevronDown, ChevronRight, Pause, Play, Plus, RotateCw, Split, Trash2 } from 'lucide-react';
import { Fragment, useEffect, useRef, useState, type MouseEvent, type ReactNode } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { pressedScope } from '#src/ui/modal.tsx';
import { LogOutButton } from '#src/usage/LogOutButton.tsx';
import { useAccountSteps } from '#src/usage/LoginSteps.tsx';
import { useInstall, useMissing } from '#src/install/install.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { ToolHeading } from '#src/usage/ToolMark.tsx';
import { Section } from '#src/settings/RegistryRow.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { usePersisted } from '#src/persist/kv.ts';
import { RowsLoading } from '#src/usage/UsageViews.tsx';
import { PlacementSetting } from '#src/usage/Placement.tsx';

/** The open cards of a list of accounts, kept across visits; `focus` opens one and scrolls to it, `openAdded` one just added, whose login
 *  starts on its own (`fresh`). */
export function useOpenCards(accounts: Account[], focus?: string) {
  const [open, setOpen] = usePersisted<string[]>('settings:accounts:open', []);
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
  return { open, toggle, openAdded, fresh, started: () => setFresh(null) };
}

/** Cards of accounts, grouped by tool when there are several. */
export function AccountCards({ accounts, cards }: { accounts: Account[]; cards: ReturnType<typeof useOpenCards> }) {
  const tools = byTool(accounts);
  const plans = new Map((useAccountUsage().data?.accounts ?? []).map((u) => [u.name, u.plan]));
  return (
    <>
      {tools.map((t) => (
        <Fragment key={t.vendor}>
          {tools.length > 1 && (
            <div className="px-4">
              <ToolHeading vendor={t.vendor} />
            </div>
          )}
          {t.accounts.map((a) => (
            <Card
              key={a.name}
              account={a}
              grouped={tools.length > 1}
              plan={plans.get(a.name)}
              open={cards.open.includes(a.name)}
              toggle={() => cards.toggle(a.name)}
              autoLogin={cards.fresh === a.name}
              onStarted={cards.started}
            />
          ))}
        </Fragment>
      ))}
    </>
  );
}

/** `focus`: an account whose card opens and scrolls into view. Only the viewer's own accounts: others' are opened from People. */
export function AccountsTab({ focus }: { focus?: string }) {
  const q = useAccounts();
  const me = useMe();
  const accounts = (q.data?.accounts ?? []).filter((a) => !a.person || a.person.key === me);
  const cards = useOpenCards(accounts, focus);
  return (
    <ScrollFade keep="accounts" className="min-h-0 flex-1">
      <div className="mx-auto w-full max-w-180 px-4">
        <div className="flex flex-col gap-6 pb-8 pt-3">
          <div className="flex items-end justify-between gap-4">
            <div className="flex flex-col gap-1">
              <h1 className="font-semibold text-fg">AI accounts</h1>
              <p className="text-sm text-muted">The Claude and Codex plans your agents work on.</p>
            </div>
            <span className="flex-1" />
            <AddAccount onAdded={cards.openAdded} />
          </div>
          <div className="flex flex-col divide-y divide-border rounded-xl border border-border bg-bg">
            <ClaudeNotice />
            <CodexNotice />
            {q.isPending && <RowsLoading rows={6} />}
            {q.isError && <LoadFailed what="Accounts" retry={q.refetch} error={q.error} busy={q.isFetching} />}
            {q.isSuccess && !accounts.length && <p className="px-4 py-3 text-sm text-muted">No AI accounts yet</p>}
            <AccountCards accounts={accounts} cards={cards} />
          </div>
          {accounts.length > 1 && (
            <Section title="Placing agents" icon={<Split size={16} />}>
              <PlacementSetting />
            </Section>
          )}
        </div>
      </div>
    </ScrollFade>
  );
}

/** One click adds an account of the picked tool and starts its login. The daemon names it: a name picked here from a list not yet showing
 *  the last add would be one already taken. Codex missing is added all the same and installed meanwhile; its row shows the install. */
function AddAccount({ onAdded }: { onAdded: (name: string) => void }) {
  const add = useWrite('account.add', 'new');
  const addAccount = (vendor: 'claude' | 'codex') => {
    add.mutate({ vendor }, { onSuccess: (r) => onAdded(r.account) });
  };
  const codexMissing = useMissing('codex') !== null;
  const codex = useInstall('codex');
  const addCodex = () => {
    addAccount('codex');
    if (codexMissing) codex.start();
  };
  return (
    <Menu
      align="end"
      trigger={
        <Button variant="primary" icon={<Plus />} busy={add.isPending}>
          Add account
          <ChevronDown size={14} />
        </Button>
      }
    >
      <MenuItem icon={<ToolLogo tool="claude" size={14} brand />} onClick={() => addAccount('claude')}>
        Claude
      </MenuItem>
      <MenuItem icon={<ToolLogo tool="codex" size={14} />} onClick={addCodex}>
        Codex
      </MenuItem>
    </Menu>
  );
}

/** One account: the row (a button that opens it, or Log in when it is logged out), and opened, its Login row and the bottom row. */
function Card({
  account: a,
  grouped,
  plan,
  open,
  toggle,
  autoLogin,
  onStarted,
}: {
  account: Account;
  grouped: boolean;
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
          <AccountFacts
            account={a}
            grouped={grouped}
            plan={plan}
            bars={!out}
            chips={false}
            note={a.last_action?.state === 'failed' && <DidntLine what="Didn't log in" said={a.last_action.said} />}
            onRename={() => void renameAccount(a)}
          />
        </div>
        {out && (
          <NeedsTool tool={a.vendor}>
            <Login account={a} autoStart={autoLogin} onStarted={onStarted} />
          </NeedsTool>
        )}
      </div>
      <Unfold open={open} className="flex flex-col gap-2 px-4 pb-4 pl-11">
        <AccountActions account={a} out={out} />
      </Unfold>
    </section>
  );
}

/** A logged-out account whose tool is missing: its install in the row, Log in held until it lands (then `children`, whose login starts
 * by itself on a fresh add). */
function NeedsTool({ tool, children }: { tool: string; children: ReactNode }) {
  const missing = useMissing(tool) !== null;
  const install = useInstall(tool);
  if (!missing) return children;
  const name = tool === 'codex' ? 'Codex' : 'Claude';
  return (
    <div className="flex items-center gap-3 text-sm">
      {install.running ? (
        <span className="flex items-center gap-2 text-muted">
          <Spinner />
          Installing {name}
        </span>
      ) : (
        <>
          <span className="text-danger">{install.failed ? 'Install failed' : `${name} not installed`}</span>
          <Button size="sm" variant="ghost" icon={<RotateCw />} onClick={install.start}>
            {install.failed ? 'Retry' : 'Install'}
          </Button>
        </>
      )}
      <Button disabled>Log in</Button>
    </div>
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
      {!out && <AccountHistory account={a.name} vendor={a.vendor} />}
      <div className="flex flex-wrap items-center gap-3">
        {/* The same buttons side by side; Remove last. Rename is the pencil by the name. */}
        {!out && <Login account={a} bare />}
        <Button busy={save.isPending} title={a.paused ? undefined : 'New agents go to other accounts'} onClick={togglePaused}>
          {a.paused ? <Play size={13} /> : <Pause size={13} />}
          {a.paused ? 'Continue' : 'Stop new agents'}
        </Button>
        <LogOutButton account={a} />
        <Button className="text-danger" onClick={() => void removeAccount(a)}>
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
      if (!olderCall(e, hello)) toastFailed("Couldn't continue", e);
    });
  return (
    <Button busy={save.isPending} icon={<Play size={13} />} onClick={resume}>
      Continue
    </Button>
  );
}

/** Log in by URL and code: account.login starts the vendor's login and gives its URL, which opens in the browser beside the login window,
 * which takes the page's code (account.login_code) or shows the one to paste there (Codex). The code is never kept. A login another window started can be cancelled here. */
export function Login({
  account: a,
  autoStart,
  onStarted,
  bare,
}: {
  account: Account;
  /** It was just added: its login starts by itself. */
  autoStart?: boolean;
  onStarted?: () => void;
  /** Only the button (an opened row, where the email is already on its first line). */
  bare?: boolean;
}) {
  const login = useWrite('account.login', a.name);
  const cancel = useWrite('action.cancel', a.name, { inline: true });
  const startedRef = useRef(false);
  // The cluster the login was started in: its window opens later, once the reply comes, when the last-pressed scope may be another.
  const scope = useRef('');
  const start = () => {
    scope.current = pressedScope();
    login.mutate({ account: a.name });
  };
  useEffect(() => {
    if (!autoStart || startedRef.current) return;
    startedRef.current = true;
    scope.current = pressedScope();
    login.mutate({ account: a.name });
    onStarted?.();
  }, [autoStart, onStarted, login, a.name]);
  // Each login this window starts: its page in the browser, the code in a modal.
  const openSteps = useAccountSteps();
  const opened = useRef(openSteps);
  useEffect(() => {
    opened.current = openSteps;
  });
  const started = login.data;
  useEffect(() => {
    if (started?.url) void opened.current({ account: a.name, vendor: a.vendor, started }, scope.current);
  }, [started, a.name, a.vendor]);
  const run = loginRunning(a);
  if (run)
    return (
      <p className="flex items-center gap-2 text-sm text-muted">
        <Spinner />
        Logging in
        <Button variant="ghost" busy={cancel.isPending} onClick={() => a.last_action && cancel.mutate({ id: a.last_action.id })}>
          Cancel
        </Button>
      </p>
    );
  return (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      {a.login_state === 'needs_login' && (
        <span className="flex items-center gap-1.5 text-fg">
          <span aria-hidden className="size-1.5 rounded-full bg-warning" />
          Logged out
        </span>
      )}
      <Button busy={login.isPending} onClick={start}>
        {a.last_action?.state === 'failed' ? 'Try again' : a.login_state === 'ok' ? 'Log in again' : 'Log in'}
      </Button>
      {!bare && <AccountEmail account={a} before="as" />}
    </div>
  );
}
