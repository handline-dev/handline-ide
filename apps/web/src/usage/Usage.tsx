import type { Account } from '@handline/client';
import { byTool } from '#src/usage/toolOutlook.ts';
import { ToolHeading } from '#src/usage/ToolMark.tsx';
import { isMetered } from '#src/usage/tools.ts';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';
import { AccountFacts } from '#src/usage/AccountFacts.tsx';
import { AccountsLoading } from '#src/usage/AccountsLoading.tsx';
import { useAccountUsage, useAccounts, useAnswered, usePending, useRead, useWrite } from '@handline/app-data';
import { RefreshCw, TriangleAlert } from 'lucide-react';
import { Fragment, useCallback, useEffect, useRef, useState, type KeyboardEvent, type MouseEvent, type ReactNode } from 'react';
import { InCluster, useJoined } from '#src/connection/clusters.tsx';
import { HereWord } from '#src/connection/ClusterWord.tsx';
import { useFocused } from '#src/layout/focus.ts';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Page } from '#src/ui/Page.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { openSettings } from '#src/settings/open.ts';
import { AccountActions, Login, ResumeButton } from '#src/usage/AccountsTab.tsx';
import { renameAccount } from '#src/usage/AccountParts.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useNow } from '@handline/app-react';
import { uuid } from '#src/ui/uuid.ts';
import { Outlook } from '#src/usage/Outlook.tsx';
import {
  ByAgent,
  ByModel,
  COST_RANGES,
  CostPerDay,
  VIEWS,
  VIEW_ICON,
  VIEW_WORD,
  WINDOWS,
  type CostRange,
  type View,
  type Win,
} from '#src/usage/UsageViews.tsx';
import { usePersisted } from '#src/persist/kv.ts';

/** Each tool's week left as a graph, then every account on one row, by tool: its windows, the agents on it, its login. An account asked for from
 * elsewhere (an agent's account line) comes into view, marked for a moment. */
export function Usage() {
  const list = useAccounts();
  const joined = useJoined();
  const [view, setView] = usePersisted<View>('usage:view', 'accounts');
  const [win, setWin] = usePersisted<Win>('usage:window', '24h');
  const [range, setRange] = usePersisted<CostRange>('usage:cost-range', '7d');
  const accounts = list.data?.accounts ?? [];
  // What a cold open draws while it loads: the tools and as many rows of each as the last read had, as "claude:3 codex:1".
  const [last, setLast] = usePersisted<string>('usage:account-groups', 'claude:3');
  const read = byTool(accounts)
    .map((t) => `${t.vendor}:${t.accounts.length}`)
    .join(' ');
  const groups = list.data ? read : last;
  useEffect(() => {
    if (groups !== last) setLast(groups);
  }, [groups, last, setLast]);
  const shape = groups
    .split(' ')
    .filter(Boolean)
    .map((g) => ({ vendor: g.split(':')[0], rows: Number(g.split(':')[1]) }));
  const box = useRef<HTMLDivElement>(null);
  const [marked, setMarked] = useState<string | null>(null);
  const show = useCallback((name: string) => {
    box.current?.querySelector(`[data-account="${CSS.escape(name)}"]`)?.scrollIntoView({ block: 'start' });
    setMarked(name);
    setTimeout(() => setMarked(null), 1500);
  }, []);
  useFocused({ kind: 'usage', scope: '', ready: !!list.data, show });
  return (
    <ScrollFade keep="usage" className="min-h-0 flex-1">
      <Page>
        <div ref={box} className="flex flex-col gap-3 py-4">
          <Outlook
            labels={Object.fromEntries(accounts.map((a) => [a.name, a.label]))}
            tools={shape.map((g) => g.vendor).filter(isMetered)}
          />
          {/* Under the graph, one view at a time. */}
          {/* The views' bar stays at the top while their list scrolls; the view's own range sits at its right. */}
          <div className="@container sticky top-0 z-10 -mx-4 mt-4 flex flex-wrap items-center justify-between gap-3 bg-bg px-4 py-2">
            <Segmented label="View" value={view} options={VIEWS} word={(v) => VIEW_WORD[v]} icon={(v) => VIEW_ICON[v]} onChange={setView} />
            {(view === 'agents' || view === 'models') && (
              <Segmented label="Window" value={win} options={WINDOWS} word={(w) => w} onChange={setWin} />
            )}
            {view === 'cost' && <Segmented label="Range" value={range} options={COST_RANGES} word={(r) => r} onChange={setRange} />}
          </div>
          {view === 'agents' && <ByAgent win={win} />}
          {view === 'models' && <ByModel win={win} />}
          {view === 'cost' && <CostPerDay range={range} />}
          {/* Each account on one row, to read them all at once: its name, its two windows, and the agents on it. */}
          {view === 'accounts' && list.isPending && <AccountsLoading groups={shape} />}
          {view === 'accounts' && list.isError && (
            <LoadFailed what="Accounts" retry={list.refetch} error={list.error} busy={list.isFetching} />
          )}
          <div className={`@container flex flex-col ${view === 'accounts' ? '' : 'hidden'}`}>
            <AccountRows marked={marked} />
            {joined.map((j) => (
              <InCluster key={j.id} id={j.id} dim>
                <AccountRows marked={null} word={<HereWord />} />
              </InCluster>
            ))}
          </div>
          {/* One way to manage them, at the end of the list. */}
          {view === 'accounts' && (
            <Button variant="ghost" className="mx-auto" onClick={() => openSettings({ section: 'accounts' })}>
              Manage accounts →
            </Button>
          )}
        </div>
      </Page>
    </ScrollFade>
  );
}

/** Each account on one row, to read them all at once: its name, its two windows, and the agents on it; another cluster's with its name. Under a heading per
 *  tool when there are several. */
function AccountRows({ marked, word }: { marked: string | null; word?: ReactNode }) {
  const tools = byTool(useAccounts().data?.accounts ?? []);
  const grouped = tools.length > 1;
  // The plan (Ultra, Max, Pro) comes only with the usage read.
  const usage = useAccountUsage().data?.accounts ?? [];
  const plans = new Map(usage.map((u) => [u.name, u.plan]));
  // Why the daemon would not pick an account now (its week cap, an ended subscription); absent when it would.
  const notPicked = new Map(usage.flatMap((u) => (u.not_picked ? [[u.name, u.not_picked] as const] : [])));
  // The account opened under its row by a click on it; it closes when focus leaves the account.
  const [open, setOpen] = useState<string | null>(null);
  const toggle = (name: string) => setOpen(open === name ? null : name);
  const keyToggle = (e: KeyboardEvent, name: string) => {
    if (e.target !== e.currentTarget || (e.key !== 'Enter' && e.key !== ' ')) return;
    e.preventDefault();
    toggle(name);
  };
  return (
    <>
      {tools.map((t) => (
        <Fragment key={t.vendor}>
          {grouped && <ToolHeading vendor={t.vendor} />}
          {t.accounts.map((a) => (
            <div
              key={a.name}
              tabIndex={-1}
              onBlur={(e) => open === a.name && !e.currentTarget.contains(e.relatedTarget) && setOpen(null)}
              className="border-b border-border outline-none"
            >
              <section
                data-account={a.name}
                role="button"
                tabIndex={0}
                aria-expanded={open === a.name}
                aria-label={`${open === a.name ? 'Close' : 'Open'} ${a.label}`}
                // A button inside the row (rename, read again, an agent) keeps its own click.
                onClick={(e: MouseEvent) => !(e.target as Element).closest('button,a') && toggle(a.name)}
                onKeyDown={(e: KeyboardEvent) => keyToggle(e, a.name)}
                className={`relative flex scroll-mt-4 cursor-pointer flex-col gap-2 @md:flex-row @md:items-center @md:gap-x-6 py-3 transition-colors ${marked === a.name ? 'bg-selected' : ''}`}
              >
                <div className="@container min-w-0 flex-1 pr-16 @md:pr-0">
                  <AccountFacts
                    account={a}
                    grouped={grouped}
                    onRename={() => void renameAccount(a)}
                    plan={plans.get(a.name)}
                    note={<NotPicked why={notPicked.get(a.name)} needsLogin={a.login_state === 'needs_login'} />}
                  />
                </div>
                <div className="absolute top-3 right-0 flex justify-end @md:static @md:min-w-26">
                  {word}
                  {a.login_state === 'needs_login' ? (
                    <Login account={a} bare />
                  ) : a.paused ? (
                    <ResumeButton account={a} />
                  ) : (
                    <ReadAgain account={a} />
                  )}
                </div>
              </section>
              <Unfold open={open === a.name} className="pb-3">
                <AccountActions account={a} out={a.login_state === 'needs_login'} />
              </Unfold>
            </div>
          ))}
        </Fragment>
      ))}
    </>
  );
}

/** Why new agents do not go to this account, only when the founder must fix it (an ended subscription, a login): a full window
    already shows on its bars. */
function NotPicked({ why, needsLogin }: { why: Account['not_picked'] | undefined; needsLogin: boolean }) {
  if (!why || (why.kind === 'login' && needsLogin)) return null; // Needs login already says so
  if (why.kind !== 'subscription_ended' && why.kind !== 'login') return null;
  return (
    <span className="flex items-start gap-1 text-xs text-danger" title={why.text}>
      <TriangleAlert size={12} className="mt-0.5 shrink-0" />
      <span className="line-clamp-2">Not used: {why.text}</span>
    </span>
  );
}

const READ_WAIT_MS = 60_000;

/** Reads one account's usage again now. The daemon reads it at its next poll tick, so the icon spins until a reading taken after the
 * ask arrives, or a minute passes. */
function ReadAgain({ account: a }: { account: Account }) {
  const read = useWrite('account.read_usage', a.name);
  const sending = usePending('account.read_usage').some((p) => p.account === a.name);
  const asked =
    useAnswered('account.read_usage')
      .filter((r) => r.asked.account === a.name)
      .at(-1)?.at ?? -Infinity;
  const [waiting, setWaiting] = useState(false);
  const now = useNow(waiting ? 1000 : null);
  // No event tells of a reading that found the same numbers; a reading's age comes only with the usage.
  const list = useRead('accounts.list', { usage: true, roster: true }, { refetchMs: waiting ? 3000 : undefined });
  const age = list.data?.accounts.find((u) => u.name === a.name)?.age_s;
  const takenAt = age == null ? -Infinity : list.dataUpdatedAt - age * 1000;
  // The age is in whole seconds.
  const waits = takenAt + 1000 < asked && Math.max(now, asked) - asked < READ_WAIT_MS;
  if (waits !== waiting) setWaiting(waits);
  const busy = sending || waits;
  const readUsageAgain = () =>
    read.mutate({ account: a.name, request_id: uuid() }, { onError: (e) => toastFailed('Usage was not read again', e) });
  return (
    <IconButton label={`Read ${a.label}'s usage again`} disabled={busy || a.login_state === 'needs_login'} onClick={readUsageAgain}>
      <RefreshCw size={14} className={busy ? 'animate-spin' : ''} />
    </IconButton>
  );
}
