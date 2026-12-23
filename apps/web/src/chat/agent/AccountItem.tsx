import { outlookTone, shownLeftOfUsed } from '@handline/app-core/usage';
import type { Account, Window, Node } from '@handline/client';
import { Spinner } from '#src/ui/Loading.tsx';
import { agoOrDate } from '@handline/app-core/shared';
import {
  loggedInOn,
  useAccounts,
  useAgentDetail,
  useAgentDevice,
  useAgentOptions,
  useMyAccounts,
  usePending,
  useServes,
  useWrite,
} from '@handline/app-data';
import { ArrowLeftRight, ArrowRight, Ban, ChevronDown, ChevronRight, Gauge, TriangleAlert, KeyRound, Check } from 'lucide-react';
import { useState } from 'react';
import { openMoveSwitch } from '#src/chat/agent/MoveSwitch.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { CardAction, chip, MenuFact, MenuHeading, MenuRule } from '#src/chat/agent/menuParts.tsx';
import { focusIn } from '#src/layout/focus.ts';
import { useOpenable } from '#src/layout/openable.tsx';
import { HoverCard, useCloseCard } from '#src/ui/HoverCard.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useAccountWindows } from '#src/usage/useAccountWindows.ts';
import { UsageBar } from '#src/usage/UsageBar.tsx';
import { Refs } from '#src/ui/refs.tsx';
import { AccountName } from '#src/usage/AccountName.tsx';
import { useLoginWindow } from '#src/usage/LoginSteps.tsx';
import { openSettings } from '#src/settings/open.ts';

/** The account the agent runs on: its name, with a mark when its short window runs out before its reset at its pace, the login is gone, or the daemon is
 * about to move the agent off it. Resting on it shows the account's windows, who shares it, and this agent's last moves, with a
 * move to another account and a way to the Usage tab. A click keeps that card open. */
export function AccountItem({ agent, account, fire }: { agent: string; account: string; fire: string | null }) {
  const accounts = useAccounts().data?.accounts ?? [];
  const mine = accounts.find((a) => a.name === account);
  const usage = useOpenable('usage', { focus: () => focusIn('usage', '', account) });
  const high = outlookTone(mine?.five_hour) !== 'ok';
  const login = mine?.login_state === 'needs_login';
  const moving = fire === 'usage' || fire === 'usage_7d';
  const moves = (mine?.moves ?? [])
    .filter((m) => m.agent === agent)
    .slice(-2)
    .reverse();
  return (
    <HoverCard
      pin
      trigger={
        <button type="button" className={chip}>
          <KeyRound size={13} className="shrink-0" />
          <span className="truncate">{mine?.label ?? account}</span>
          {login ? (
            <TriangleAlert size={12} className="shrink-0 text-danger" aria-label="needs login" />
          ) : moving ? (
            <ArrowLeftRight size={12} className="shrink-0 text-warning-text" aria-label="moves to another account soon" />
          ) : (
            high && <span className="size-1.5 shrink-0 rounded-full bg-warning" aria-label="usage runs short" />
          )}
        </button>
      }
    >
      <div className="flex min-w-64 flex-col gap-2 px-2 pt-1 pb-2">
        {login && <p className="text-xs text-danger">Needs login</p>}
        {moving && <p className="text-xs text-warning-text">Near limit · switching account soon</p>}
        {mine && <Windows account={mine} />}
      </div>
      {mine?.email && <MenuFact name="Email">{mine.email}</MenuFact>}
      {mine && <MenuFact name="Agents on it">{mine.agents.length}</MenuFact>}
      {moves.length > 0 && (
        <>
          <MenuRule />
          <MenuHeading>Last moves</MenuHeading>
          {moves.map((m) => (
            <MenuFact key={m.at} name={agoOrDate(m.at)}>
              {m.from ? <AccountName name={m.from} /> : '—'} → <AccountName name={m.to} />, <Refs text={m.reason} />
            </MenuFact>
          ))}
        </>
      )}
      <MenuRule />
      <MoveTo agent={agent} account={account} />
      <CardAction icon={<Gauge size={14} />} {...usage}>
        Open usage
      </CardAction>
      <CardAction icon={<KeyRound size={14} />} onClick={() => openSettings({ section: 'accounts', account })}>
        Account details
      </CardAction>
    </HoverCard>
  );
}

function Windows({ account }: { account: Account }) {
  return useAccountWindows(account).map((b) => (
    <UsageBar key={b.name} name={b.name} span={b.spanMs} w={b.w} age={account.age_s} none={b.none} />
  ));
}

/** "Move to another account", unfolding the other accounts in place. */
function MoveTo({ agent, account }: { agent: string; account: string }) {
  const [open, setOpen] = useState(false);
  const choices = useMoveChoices(agent, account);
  if (!choices) return null;
  return (
    <>
      <CardAction icon={open ? <ChevronDown size={14} /> : <ChevronRight size={14} />} onClick={() => setOpen(!open)}>
        Move to another account
      </CardAction>
      {open && <MoveSections agent={agent} choices={choices} />}
    </>
  );
}

/** The accounts an agent may move to, by tool (its own first). `withCurrent`: its own account is in the list too, checked. Null while the
 *  daemon does not serve a move or nothing is left to move to. */
export function useMoveChoices(agent: string, account: string, { withCurrent = false }: { withCurrent?: boolean } = {}) {
  const accounts = useAccounts().data?.accounts ?? [];
  const served = useServes('agent.move').served;
  const titles = useAgentOptions(agent).data?.tool_models ?? [];
  const vendor = accounts.find((a) => a.name === account)?.vendor;
  const device = useAgentDevice(agent);
  const mine = useMyAccounts();
  const missing = (a: Account) => (device ? !loggedInOn(a, device) : a.login_state === 'needs_login');
  const others = accounts
    .filter((a) => a.name !== account && (!missing(a) || (!!device && mine.includes(a))))
    .sort((x, y) => Number(missing(x)) - Number(missing(y)));
  if (!served || !others.length) return null;
  const listed = withCurrent ? [...accounts.filter((a) => a.name === account), ...others] : others;
  const tools = [...new Set(listed.map((a) => a.vendor))].sort((x, y) => Number(y === vendor) - Number(x === vendor));
  return { accounts: listed, tools, titles, vendor, device, missing, account };
}

/** Under a heading per tool, with the room each account has left. One of its own tool moves on a click; another tool's opens the Switch modal,
 *  where the model it runs there is picked. The person's own accounts not logged in on the agent's device come last of their tool: each logs
 *  in there first. */
export function MoveSections({
  agent,
  choices,
  indent = true,
}: {
  agent: string;
  choices: NonNullable<ReturnType<typeof useMoveChoices>>;
  indent?: boolean;
}) {
  const { accounts, tools, titles, vendor, device, missing, account } = choices;
  return tools.map((tool) => (
    <div key={tool} className="flex flex-col">
      <span className={`flex items-center gap-1.5 pt-1 pb-0.5 text-xs text-muted ${indent ? 'pl-8' : 'pl-2'}`}>
        <ToolLogo tool={tool} size={12} />
        {titles.find((m) => m.tool === tool)?.tool_title ?? tool}
      </span>
      {accounts
        .filter((a) => a.vendor === tool)
        .map((a) => (
          <MoveRow
            key={a.name}
            agent={agent}
            to={a}
            across={tool !== vendor}
            current={a.name === account}
            indent={indent}
            loginOn={missing(a) ? device : undefined}
          />
        ))}
    </div>
  ));
}

const MOVE_GO = { label: 'Log in and move', icon: <ArrowRight /> };

/** One account to move to: its name and room left. `across`: it is another tool's, so a click closes the card and opens the Switch modal.
 * `loginOn`: the agent's device, where the account is not logged in: a click logs it in there, then moves. */
function MoveRow({
  agent,
  to,
  across,
  current = false,
  indent = true,
  loginOn,
}: {
  agent: string;
  to: Account;
  across: boolean;
  /** The account it runs on now: checked, not pressable. */
  current?: boolean;
  indent?: boolean;
  loginOn?: Pick<Node, 'id' | 'name' | 'online'>;
}) {
  const login = useLoginWindow();
  const move = useWrite('agent.move', agent);
  const moving = usePending('agent.move').find((w) => w.agent === agent);
  const refused = useAgentDetail(agent).data?.model_refused_on ?? [];
  const closeCard = useCloseCard();
  const options = useAgentOptions(agent);
  // Refusals are judged for the agent's current model, which another tool's account does not run.
  const offline = loginOn && !loginOn.online ? `${loginOn.name} is offline` : undefined;
  const why = across ? undefined : (refused.find((r) => r.account === to.name)?.why ?? offline);
  const busy = moving?.account === to.name || login.busy;
  const press = () => {
    const go = () => void move.mutateAsync({ agent, account: to.name }).catch((err: unknown) => toastFailed('Not done', err));
    if (!across && loginOn) {
      const aim = { account: to.name, vendor: to.vendor, machine: loginOn.id };
      return void login.open(aim, { go: MOVE_GO, opened: closeCard }).then((done) => done && go());
    }
    if (!across) return go();
    closeCard();
    void options.refetch();
    openMoveSwitch(agent, to, to.weekly ? shownLeftOfUsed(to.weekly.used_pct) : undefined);
  };
  return (
    <button
      type="button"
      disabled={current || !!moving || !!why || login.busy}
      title={why}
      aria-busy={busy}
      onClick={press}
      className={`flex h-7 w-full items-center justify-between gap-6 rounded-sm pr-2 ${indent ? 'pl-8' : 'pl-2'} text-sm text-fg outline-none hover:bg-hover focus-visible:bg-hover disabled:cursor-not-allowed disabled:hover:bg-transparent ${current ? '' : 'disabled:text-muted'}`}
    >
      {to.label}
      <span className="grid text-xs text-muted tabular-nums">
        <span
          title={!why && !loginOn && to.five_hour ? `5-hour ${shownLeftOfUsed(to.five_hour.used_pct)}% left` : undefined}
          className={`col-start-1 row-start-1 ${busy ? 'invisible' : ''}`}
        >
          {why ? (
            <span className="flex items-center gap-1">
              <Ban size={12} aria-hidden />
              {why}
            </span>
          ) : loginOn ? (
            `Not logged in on ${loginOn.name}`
          ) : current ? (
            to.five_hour && `${shownLeftOfUsed(to.five_hour.used_pct)}% left`
          ) : (
            to.five_hour && paceWord(to.five_hour)
          )}
        </span>
        {busy && <Spinner size={12} className="col-start-1 row-start-1 justify-self-end" />}
      </span>
      {current && <Check size={14} className="-ml-4 shrink-0 text-muted" aria-label="current" />}
    </button>
  );
}

/** "5-hour 12% left" of an account, nothing when it has no 5-hour window. */
export const fiveHourLeft = (a: Account | undefined) =>
  a?.five_hour ? `5-hour ${shownLeftOfUsed(a.five_hour.used_pct)}% left` : undefined;

/** A window's verdict as the status bar says it. */
const paceWord = (w: Window): string => (outlookTone(w) === 'ok' ? 'On pace' : 'Runs out before reset');
