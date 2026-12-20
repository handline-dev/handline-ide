import { shownLeftOfUsed } from '@handline/app-core/usage';
import type { Account, Window } from '@handline/client';
import { Spinner } from '#src/ui/Loading.tsx';
import { agoOrDate } from '@handline/app-core/shared';
import { useAccounts, useAgentDetail, usePending, useServes, useWrite } from '@handline/app-data';
import { ArrowLeftRight, Ban, Check, ChevronDown, ChevronRight, Gauge, Pin, TriangleAlert, KeyRound } from 'lucide-react';
import { useAccountPin } from '#src/chat/agent/accountPin.ts';
import { useState } from 'react';
import { CardAction, chip, MenuFact, MenuHeading, MenuRule } from '#src/chat/agent/menuParts.tsx';
import { focusIn } from '#src/layout/focus.ts';
import { useOpenable } from '#src/layout/openable.tsx';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useAccountWindows } from '#src/usage/useAccountWindows.ts';
import { UsageBar, outlookTone } from '#src/usage/UsageBar.tsx';
import { Refs } from '#src/ui/refs.tsx';
import { AccountName } from '#src/usage/AccountName.tsx';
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
            <ArrowLeftRight size={12} className="shrink-0 text-warning" aria-label="moves to another account soon" />
          ) : (
            high && <span className="size-1.5 shrink-0 rounded-full bg-warning" aria-label="usage runs short" />
          )}
        </button>
      }
    >
      <div className="flex min-w-64 flex-col gap-2 px-2 pt-1 pb-2">
        {login && <p className="text-xs text-danger">Needs login</p>}
        {moving && <p className="text-xs text-warning">Near limit · switching account soon</p>}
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
      <PinItem agent={agent} />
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

/** "Move to another account", unfolding the other accounts in place with the room each has left. */
function MoveTo({ agent, account }: { agent: string; account: string }) {
  const [open, setOpen] = useState(false);
  const accounts = useAccounts().data?.accounts ?? [];
  const move = useWrite('agent.move', agent);
  const moving = usePending('agent.move').find((w) => w.agent === agent);
  const served = useServes('agent.move').served;
  const refused = useAgentDetail(agent).data?.model_refused_on ?? [];
  // Only its own tool's: another tool's account is reached by picking a model of that tool.
  const vendor = accounts.find((a) => a.name === account)?.vendor;
  const others = accounts.filter((a) => a.name !== account && a.vendor === vendor && a.login_state !== 'needs_login');
  if (!served || !others.length) return null;
  const toggleOpen = () => {
    setOpen(!open);
  };
  return (
    <>
      <CardAction icon={open ? <ChevronDown size={14} /> : <ChevronRight size={14} />} onClick={toggleOpen}>
        Move to another account
      </CardAction>
      {open &&
        others.map((a) => {
          const why = refused.find((r) => r.account === a.name)?.why;
          const moveToAccount = () => void move.mutateAsync({ agent, account: a.name }).catch((e: unknown) => toastFailed('Not done', e));
          return (
            <button
              key={a.name}
              type="button"
              disabled={!!moving || !!why}
              title={why}
              aria-busy={moving?.account === a.name}
              onClick={moveToAccount}
              className="flex h-7 w-full items-center justify-between gap-6 rounded-sm pr-2 pl-8 text-sm text-fg outline-none hover:bg-hover focus-visible:bg-hover disabled:cursor-not-allowed disabled:text-muted disabled:hover:bg-transparent"
            >
              {a.label}
              <span className="grid text-xs text-muted tabular-nums">
                <span
                  title={!why && a.five_hour ? `5-hour ${shownLeftOfUsed(a.five_hour.used_pct)}% left` : undefined}
                  className={`col-start-1 row-start-1 ${moving?.account === a.name ? 'invisible' : ''}`}
                >
                  {why ? (
                    <span className="flex items-center gap-1">
                      <Ban size={12} aria-hidden />
                      {why}
                    </span>
                  ) : (
                    a.five_hour && paceWord(a.five_hour)
                  )}
                </span>
                {moving?.account === a.name && <Spinner size={12} className="col-start-1 row-start-1 justify-self-end" />}
              </span>
            </button>
          );
        })}
    </>
  );
}

/** "Pin to this account": the agent stays on this account at a limit and waits for its reset, instead of moving. */
function PinItem({ agent }: { agent: string }) {
  const pin = useAccountPin(agent);
  if (!pin.ready) return null;
  return (
    <CardAction icon={<Pin size={14} />} aria-pressed={pin.pinned} disabled={pin.saving} onClick={() => pin.set(!pin.pinned)}>
      <span className="flex-1 text-left">Pin to this account</span>
      {pin.pinned && <Check size={14} className="text-accent" aria-hidden />}
    </CardAction>
  );
}

/** A window's verdict as the status bar says it. */
const paceWord = (w: Window): string => (outlookTone(w) === 'ok' ? 'On pace' : 'Runs out before reset');
