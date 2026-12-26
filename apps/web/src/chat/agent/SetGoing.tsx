// The one button that gets a stopped, held or sleeping agent going: the chat's hold card and a person's card in the town show the same.
import { setGoingOf, type SetGoing } from '@handline/app-core/agents';
import { roomRows } from '@handline/app-core/usage';
import { useAccounts, useAccountsThere, useAgents, usePending, useUnstall, useWrite } from '@handline/app-data';
import { AlarmClock, ArrowRightLeft, LogIn, RotateCw, SquareTerminal } from 'lucide-react';
import type { ComponentProps, ReactNode } from 'react';
import { activityOf } from '@handline/app-core/shared';
import { useLost } from '#src/connection/lost.ts';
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
  const there = useAccountsThere(agent, a?.account_switch?.from);
  if (!a) return null;
  const act = activityOf(a);
  const login = act === 'error' && accounts.find((x) => x.name === a.account)?.login_state === 'needs_login';
  const s = a.account_switch;
  const offer = a.needs_you?.kind === 'switch_offer' ? a.needs_you : null;
  const spare = s ? roomRows(there, s.from, offer?.account).find((r) => !r.current) : undefined;
  const go = setGoingOf(a, act, { login, spare: !!spare });
  return go ? { go, account: spare?.name ?? null, room: spare?.room ?? null } : null;
}

/** The accounts a waiting agent could switch to, the one with the most room first (the rows a switch menu shows). */
export function useSwitchRows(agent: string) {
  const a = useAgents().data?.agents.find((x) => x.key === agent);
  const there = useAccountsThere(agent, a?.account_switch?.from);
  const offer = a?.needs_you?.kind === 'switch_offer' ? a.needs_you : null;
  return a?.account_switch ? roomRows(there, a.account_switch.from, offer?.account) : [];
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
        Try again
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
