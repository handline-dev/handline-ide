// The one button that gets a stopped, held or sleeping agent going: the chat's hold card and a person's card in the town show the same.
import { setGoingOf, type SetGoing } from '@handline/app-core/agents';
import { type limitLine, shownLeftOfUsed, switchRows } from '@handline/app-core/usage';
import { toolName, useAccounts, useAgents, usePending, useUnstall, useWrite } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import { AlarmClock, ArrowLeftRight, ArrowRightLeft, LogIn, RotateCw, SquareTerminal } from 'lucide-react';
import type { ComponentProps, ReactNode } from 'react';
import { activityOf, clockOrDay } from '@handline/app-core/shared';
import { useLost } from '#src/connection/lost.ts';
import { openMoveSwitch } from '#src/chat/agent/MoveSwitch.tsx';
import { openSettings } from '#src/settings/open.ts';
import { useAccountLabel } from '#src/usage/AccountName.tsx';
import { Button } from '#src/ui/Button.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** `room`: the whole percent left on that account in its tighter window, null when not known. */
export type Going = { go: SetGoing; account: string | null; room: number | null };

/** What gets `agent` going, with the account a switch would take (the switch card's first pick); null when nothing fits. */
export function useSetGoing(agent: string): Going | null {
  const a = useAgents().data?.agents.find((x) => x.key === agent);
  const accounts = useAccounts().data?.accounts ?? [];
  const rows = useSwitchRows(agent);
  if (!a) return null;
  const act = activityOf(a);
  const login = act === 'error' && accounts.find((x) => x.name === a.account)?.login_state === 'needs_login';
  const go = setGoingOf(a, act, { login });
  if (!go) return null;
  if (go === 'switch_tool') return { go, account: a.limit_wait?.other_tools[0] ?? null, room: null };
  const spare = go === 'switch' ? rows.find((r) => !r.current) : undefined;
  // No button until the accounts are read: it would name none.
  if (go === 'switch' && !spare) return null;
  return { go, account: spare?.name ?? null, room: spare?.room ?? null };
}

/** The accounts a waiting agent can switch to, in the daemon's order, then its own (the rows a switch menu shows). */
export function useSwitchRows(agent: string) {
  const wait = useAgents().data?.agents.find((x) => x.key === agent)?.limit_wait;
  const accounts = useAccounts().data?.accounts ?? [];
  const now = useNow();
  return wait ? switchRows(accounts, wait, now) : [];
}

/** The names a wait at a limit is said with. */
export function useLimitContext(): Parameters<typeof limitLine>[1] {
  const label = useAccountLabel();
  const accounts = useAccounts().data?.accounts;
  return {
    account: label,
    vendorOf: (name) => accounts?.find((a) => a.name === name)?.vendor,
    // A week's reset may be days off, so another day says which.
    clock: clockOrDay,
  };
}

/** `terminal`: what opens the agent's terminal where this button is. A refusal is a toast: the card may be gone by the answer. */
export function SetGoingButton({
  agent,
  going: { go, account, room },
  terminal,
  primary = false,
}: {
  agent: string;
  going: Going;
  terminal: ComponentProps<typeof Button>;
  /** The button in its filled look, for the one thing a modal asks. */
  primary?: boolean;
}) {
  const label = useAccountLabel();
  const lost = useLost();
  const a = useAgents().data?.agents.find((x) => x.key === agent);
  const accounts = useAccounts().data?.accounts;
  const unstall = useUnstall(agent);
  // A closed agent's session resumes; one with none is started anew.
  const start = useWrite('session.start', agent);
  const switchNow = useWrite('agent.switch_now', agent);
  const unstalling = usePending('agent.unstall').some((w) => w.agent === agent);
  const starting = usePending('session.start').some((w) => w.agent === agent);
  const switching = usePending('agent.switch_now').some((w) => w.agent === agent);
  const look = (icon: ReactNode) => (primary ? { variant: 'primary' as const, icon } : { icon });
  const call = (f: () => Promise<unknown>) => void f().catch((e: unknown) => toastFailed('Did not change', e));
  if (go === 'retry')
    return (
      <Button {...look(<RotateCw size={14} />)} busy={unstalling} disabled={lost} onClick={() => call(unstall)}>
        Restart
      </Button>
    );
  if (go === 'wake')
    return (
      <Button {...look(<AlarmClock size={14} />)} busy={starting} disabled={lost} onClick={() => call(() => start.mutateAsync({ agent }))}>
        Wake
      </Button>
    );
  if (go === 'login')
    return (
      <Button {...look(<LogIn size={14} />)} onClick={() => openSettings({ section: 'accounts', account: a?.account ?? undefined })}>
        Log in
      </Button>
    );
  if (go === 'terminal')
    return (
      <Button {...look(<SquareTerminal size={14} />)} {...terminal}>
        Open terminal
      </Button>
    );
  if (go === 'switch_tool') {
    const to = accounts?.find((x) => x.name === account);
    if (!to) return null;
    const move = () => {
      openMoveSwitch(agent, to, to.weekly ? shownLeftOfUsed(to.weekly.used_pct) : undefined);
    };
    return (
      <Button {...look(<ArrowLeftRight size={14} />)} disabled={lost} onClick={move}>
        Switch to {toolName(to.vendor)}…
      </Button>
    );
  }
  return (
    <Button
      {...look(<ArrowRightLeft size={14} />)}
      busy={switching}
      disabled={lost}
      onClick={() => account && call(() => switchNow.mutateAsync({ agent, account, request_id: uuid() }))}
    >
      Use account {account && label(account)}
      {room !== null && ` · ${room}% left`}
    </Button>
  );
}
