// In the Move window, the logins the picked device misses: a row each, ticked at first, and their run one after another in the window.
import { agentsWait, loggedInOn, toolName, useAccounts, useMoveLoginNeeds, useRead } from '@handline/app-data';
import { Check } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { AccountPick, AccountWord } from '#src/usage/LoginNeed.tsx';
import { useLoginSteps } from '#src/usage/LoginSteps.tsx';
import { loggedIn, nextLogin, notLoggedIn, rowsOf, settled, type LoginRow } from '#src/workspace/moveLogins.ts';

/** The logins `ws` misses on `machine`. `run` does the ticked ones and resolves whether the move may follow; `steps` takes the window
 * meanwhile. A read that fails asks for none: the chat's card catches a missing login later. */
export function useMoveLogins(ws: string, machine: string | undefined) {
  const read = useMoveLoginNeeds(ws, machine);
  const login = useLoginSteps();
  const accounts = useAccounts().data?.accounts;
  const device = useRead('node.status', {}).data?.nodes.find((n) => n.id === machine);
  // Read by a run that outlives the render it began in.
  const there = useRef<{ name: string; vendor: string }[]>([]);
  useEffect(() => {
    there.current = device ? (accounts ?? []).filter((a) => loggedInOn(a, device)) : [];
  }, [accounts, device]);
  const [kept, setKept] = useState<{ machine?: string; rows: LoginRow[] }>({ rows: [] });
  const rows = kept.machine === machine ? kept.rows : rowsOf(read.data ?? []);
  const keep = (next: LoginRow[]) => {
    setKept({ machine, rows: next });
    return next;
  };
  const again = async (now: LoginRow[]) => {
    const { data } = await read.refetch();
    return data ? keep(settled(now, data, there.current)) : now;
  };
  const run = async (): Promise<boolean> => {
    if (!machine || nextLogin(rows) < 0) return true;
    login.begin();
    let now = await again(rows.map((r) => ({ ...r, failed: undefined })));
    let done = 0;
    try {
      for (let at = nextLogin(now); at >= 0; at = nextLogin(now)) {
        const total = done + now.filter((r) => r.on && !r.done).length;
        const { vendor, account: picked } = now[at];
        const { account, end } = await login.run(
          { account: picked, vendor, machine },
          { size: 'xl', count: total > 1 ? `${done + 1} of ${total}` : undefined },
        );
        if (end !== 'done') {
          keep(notLoggedIn(now, at, { account, failed: end === 'cancelled' ? undefined : end.failed }));
          return false;
        }
        done += 1;
        const marked = keep(loggedIn(now, at, account));
        now = await again(marked);
        if (login.stopped()) return false;
      }
      return true;
    } catch {
      return false; // the daemon refused the start: its write has said why
    } finally {
      login.hide();
    }
  };
  return {
    rows,
    change: (at: number, to: Partial<LoginRow>) => keep(rows.map((r, i) => (i === at ? { ...r, ...to } : r))),
    reading: read.isLoading,
    asks: nextLogin(rows) >= 0,
    run,
    steps: login.steps,
    cancel: login.cancel,
  };
}

export function LoginRows({
  rows,
  device,
  disabled,
  change,
}: {
  rows: LoginRow[];
  device: string;
  disabled: boolean;
  change: (at: number, to: Partial<LoginRow>) => void;
}) {
  const accounts = useAccounts().data?.accounts ?? [];
  const find = (name?: string) => accounts.find((a) => a.name === name);
  if (rows.length === 0) return null;
  return (
    <div role="group" aria-label={`Log in on ${device}`} className="flex flex-col pt-4 text-sm">
      <span className="pb-1 text-muted">Log in on {device}</span>
      {rows.map((r, at) => {
        const picked = find(r.account);
        const word = picked ?? { vendor: r.vendor, label: `New ${toolName(r.vendor)} account` };
        const ticked = r.on && !r.done;
        const count = r.on || r.done ? `${r.agents} ${r.agents === 1 ? 'agent' : 'agents'}` : agentsWait(r.agents);
        return (
          <div key={at} className="flex min-h-11 flex-wrap items-center gap-x-3 border-b border-border py-1.5">
            <span className="grid w-4 shrink-0 place-items-center">
              {!r.done && (
                <input
                  type="checkbox"
                  aria-label={`Log in to ${word.label}`}
                  checked={r.on}
                  disabled={disabled}
                  onChange={() => change(at, { on: !r.on })}
                  className="size-4 accent-accent"
                />
              )}
            </span>
            {ticked && picked ? (
              <AccountPick
                accounts={r.accounts.flatMap((n) => find(n) ?? [])}
                picked={picked}
                disabled={disabled}
                onPick={(account) => change(at, { account, failed: undefined })}
              />
            ) : (
              <AccountWord account={word} dim={!r.on && !r.done} />
            )}
            <span className={`shrink-0 text-xs text-muted tabular-nums ${r.on || r.done ? '' : 'opacity-50'}`}>{count}</span>
            {r.done && (
              <span className="ml-auto flex items-center gap-1.5 text-success">
                <Check size={14} aria-hidden />
                Logged in
              </span>
            )}
            {r.failed !== undefined && !r.done && <span className="ml-auto break-words text-danger">Login failed: {r.failed}</span>}
          </div>
        );
      })}
    </div>
  );
}
