// What a right-click on a row of Requests offers, and what can be done to several picked rows at once: put off, give back, allow or deny.
import { bulkNames, bulkOf, laterKey, pickGroup, pickRange, type Picked } from '@handline/app-core/requests';
import {
  grantOf,
  isRefused,
  useAnyUnread,
  useCardOnlyIds,
  useNameOf,
  usePending,
  useProposals,
  useWrite,
  tellFailedRows,
  type WriteMethod,
} from '@handline/app-data';
import type { PendingRequest, RequestsViewRow } from '@handline/client';
import { Check, CheckCheck, Clock, MessageSquare, Trash2, Undo2, X } from 'lucide-react';
import { createContext, useContext, useEffect, useRef, useState, type ComponentProps, type ReactNode } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { chatOf } from '#src/layout/kinds.tsx';
import { useDiscardAsking } from '#src/requests/discardAsking.tsx';
import { LATER_NOW, LaterItems, LaterMenu } from '#src/requests/LaterMenu.tsx';
import { OpenItems } from '#src/layout/openable.tsx';
import { useKept, useStore } from '@handline/app-react';
import { sayRefusal } from '#src/ui/refusal.tsx';
import { Button } from '#src/ui/Button.tsx';
import { ContextMenu, Menu, MenuItem, MenuSeparator, SubMenu } from '#src/ui/Menu.tsx';
import { countOne, newTally, toastSettledSummary } from '#src/ui/settledSummary.ts';
import { toast } from '#src/ui/toast.tsx';

type Pick = {
  picked: Map<string, Picked>;
  toggle: (x: Picked) => void;
  /** A Shift-click on `x`'s box: the shown rows from the last one clicked to `x` take that row's state (pickRange). */
  range: (x: Picked) => void;
  /** Each listed row says it is there, so a range can find the rows between two. */
  listed: Map<string, Picked>;
  /** Picks, or with `on` false unpicks, every row given: a section's box. */
  pickAll: (rows: Picked[], on: boolean) => void;
  /** The rows an action of the bar would act on, while the pointer is on it: they stand out. */
  hint: ReadonlySet<string> | null;
  setHint: (keys: ReadonlySet<string> | null) => void;
  clear: () => void;
  /** Select mode: the rows and the section headings show their boxes only while it is on; leaving it unpicks everything. */
  selecting: boolean;
  setSelecting: (on: boolean) => void;
  /** Drops the picked rows that are no longer listed. */
  keep: (keys: ReadonlySet<string>) => void;
};
/** Whether a row's write is on its way: it dims until that lands. */
export function useRowBusy(): (x: Picked) => boolean {
  const decided = usePending('proposal.decide');
  const given = usePending('task.turn.pop');
  const putOff = usePending('prefs.set');
  return ({ p }) => {
    if (!p) return false;
    if (p.source === 'proposal' && decided.some((w) => String(w.proposal) === p.id)) return true;
    if (p.task !== null && given.some((w) => w.task === p.task)) return true;
    const later = laterKey(p);
    return !!later && putOff.some((w) => later in (w.changes.nav?.later ?? {}));
  };
}

const NOT_SELECTING = false;
const PickCtx = createContext<Pick | null>(null);

/** Rows that are not picked with the rest (another cluster's): `off` leaves the pick on. */
export function NoPick({ off, children }: { off?: boolean; children: ReactNode }) {
  return off ? children : <PickCtx.Provider value={null}>{children}</PickCtx.Provider>;
}

/** Holds the picked rows of one Requests view; the Alerts popover has none, so its rows only open. */
export function PickProvider({ children }: { children: ReactNode }) {
  // Kept with the tab, as its open row is: leaving Requests and coming back keeps what was checked.
  const [picked, setPicked] = useKept('picked', new Map<string, Picked>());
  const [selecting, setSelecting] = useKept('selecting', NOT_SELECTING);
  const rowBusy = useRowBusy();
  const [hint, setHint] = useState<ReadonlySet<string> | null>(null);
  const list = useRef<HTMLDivElement>(null);
  const [listed] = useState(() => new Map<string, Picked>());
  const anchor = useRef<string | null>(null);
  const value: Pick = {
    picked,
    hint,
    listed,
    range: (x) => {
      const keys = [...(list.current?.querySelectorAll<HTMLElement>('[data-pick-key]') ?? [])].map((el) => el.dataset.pickKey!);
      const { keys: span, on } = pickRange({ shown: keys, anchor: anchor.current, clicked: x.key, picked: (k) => picked.has(k) });
      anchor.current = x.key;
      value.pickAll(
        span.flatMap((k) => listed.get(k) ?? []).filter((x) => !rowBusy(x)),
        on,
      );
    },
    toggle: (x) => {
      anchor.current = x.key;
      setPicked((m) => {
        const first = m.values().next().value;
        if (first && pickGroup(first) !== pickGroup(x)) return m; // the other kind is dimmed, not picked
        const n = new Map(m);
        if (!n.delete(x.key)) n.set(x.key, x);
        return n;
      });
    },
    pickAll: (rows, on) =>
      setPicked((m) => {
        const n = new Map(m);
        // One kind at a time: the kind already picked, else the first row's.
        const kind = m.values().next().value ?? rows[0];
        for (const x of kind ? rows.filter((r) => pickGroup(r) === pickGroup(kind)) : []) {
          if (on) n.set(x.key, x);
          else n.delete(x.key);
        }
        return n;
      }),
    clear: () => setPicked(new Map()),
    selecting,
    setSelecting: (on) => {
      setSelecting(on);
      if (!on) setPicked(new Map());
    },
    setHint,
    keep: (keys) => setPicked((m) => ([...m.keys()].every((k) => keys.has(k)) ? m : new Map([...m].filter(([k]) => keys.has(k))))),
  };
  return (
    <PickCtx.Provider value={value}>
      <div ref={list} className="contents">
        {children}
      </div>
    </PickCtx.Provider>
  );
}
export const usePick = () => useContext(PickCtx);

/** A Requests row as requests.view gives it: the fields its menu needs come with it. */
const viewRow = (p: PendingRequest | undefined) => p as RequestsViewRow | undefined;
/** The tasks whose top turn the founder holds, among these rows: only there does Give back pass a turn, and not end an agent's. */
const myTurns = (rows: Picked[]): ReadonlySet<number> =>
  new Set(rows.flatMap((x) => (x.p?.task != null && viewRow(x.p)?.my_turn ? [x.p.task] : [])));

// `all` says the failures, once for all the rows.
const SAID_BY_ALL = { inline: true };

/** The writes behind the menu: each runs on every row given and says in a toast when one fails. */
export function useRowActions() {
  const pop = useWrite('task.turn.pop', undefined, SAID_BY_ALL);
  const prefs = useWrite('prefs.set', undefined, SAID_BY_ALL);
  const store = useStore();
  type Row = { keys: string[]; run: () => Promise<unknown> };
  /** Says which rows failed: the picks keep them. */
  const all = async (method: WriteMethod, what: string, rows: Row[]): Promise<string[]> => {
    const settled = await Promise.allSettled(rows.map((r) => r.run()));
    const failed = rows.flatMap((r, i) => {
      const s = settled[i];
      return s?.status === 'rejected' ? [{ r, why: s.reason as unknown }] : [];
    });
    tellFailedRows(store, method, {
      failed,
      again: (rows) =>
        void all(
          method,
          what,
          rows.map((f) => f.r),
        ),
    });
    const refused = failed.filter((f) => isRefused(f.why));
    if (refused.length === 1) sayRefusal(refused[0].why);
    else if (refused.length) toast(`${refused.length} of ${rows.length} not ${what}`, { tone: 'warning' });
    return failed.flatMap((f) => f.r.keys);
  };
  type On = { keys: string[]; task: number };
  const decide = useWrite('proposal.decide', undefined, SAID_BY_ALL);
  const discard = useWrite('task.discard', undefined, SAID_BY_ALL);
  const seen = useWrite('task.seen', undefined, SAID_BY_ALL);
  return {
    /** Each open request the person made is discarded. */
    discard: (on: { keys: string[]; task: number }[], how: { confirm_request_work?: true }) =>
      all(
        'task.discard',
        'discarded',
        on.map((x) => ({ keys: x.keys, run: () => discard.mutateAsync({ task: x.task, ...how }) })),
      ),
    /** Each finished request is marked read: it leaves Done. */
    markRead: (on: { keys: string[]; task: number }[]) =>
      all(
        'task.seen',
        'marked read',
        on.map((x) => ({ keys: x.keys, run: () => seen.mutateAsync({ task: x.task }) })),
      ),
    /** Each proposal answered; an Allow names the subject its row showed, as the row's own Allow does. */
    answer: async (on: { keys: string[]; proposal: number; p?: PendingRequest }[], decision: 'approve' | 'reject') => {
      const tally = newTally();
      const failed = await all(
        'proposal.decide',
        decision === 'approve' ? 'allowed' : 'denied',
        on.map((x) => {
          const subject = viewRow(x.p)?.proposal?.subject;
          return {
            keys: x.keys,
            run: () =>
              countOne(tally, () =>
                decide.mutateAsync({
                  proposal: x.proposal,
                  decision,
                  ...(decision === 'approve' && subject ? { subject } : {}),
                  ...(decision === 'approve' ? grantOf(viewRow(x.p)?.proposal) : {}),
                }),
              ),
          };
        }),
      );
      if (on.length > 1) toastSettledSummary(tally, decision === 'approve' ? 'allowed' : 'denied');
      return failed;
    },
    giveBack: (on: On[]) =>
      all(
        'task.turn.pop',
        'given back',
        on.map((x) => ({ keys: x.keys, run: () => pop.mutateAsync({ task: x.task, outcome: 'pass' }) })),
      ),
    /** Puts each off until that time; LATER_NOW brings it back. */
    later: (on: { keys: string[]; later: string }[], until: string) =>
      all(
        'prefs.set',
        until === LATER_NOW ? 'brought back' : 'put off',
        on.map((x) => ({
          keys: x.keys,
          run: () => prefs.mutateAsync({ changes: { nav: { later: { [x.later]: { until } } } } }),
        })),
      ),
  };
}

/** What can be done to all the picked rows, the same in the floating bar (as buttons) and a picked row's right-click (as items). */
function useBulk() {
  const pick = usePick();
  const act = useRowActions();
  const asking = useDiscardAsking();
  const picked = [...(pick?.picked.values() ?? [])];
  const cardOnly = useCardOnlyIds();
  const b = bulkOf(picked, myTurns(picked), cardOnly);
  const unread = useAnyUnread(b.answer.map((x) => x.proposal));
  const kindsUnknown = !useProposals().data; // a preferences review is not known to be one until the list arrives
  const name = bulkNames(b);
  // Done, the picks keep only the rows that failed.
  const then = (run: Promise<string[]>) => void run.then((failed) => pick?.keep(new Set(failed)));
  const keys = (on: { keys: string[] }[]) => on.flatMap((x) => x.keys);
  // One question for all the picked requests; not gone on with, they stay picked.
  const discardAll = async (anchor: HTMLElement) => {
    const how = await asking(
      anchor,
      b.discard.map((x) => x.task),
    );
    if (how) then(act.discard(b.discard, how));
  };
  return {
    discard: b.discard.length
      ? { label: name.discard, keys: keys(b.discard), run: (anchor: HTMLElement) => void discardAll(anchor) }
      : null,
    markRead: b.markRead.length ? { label: name.markRead, keys: keys(b.markRead), run: () => then(act.markRead(b.markRead)) } : null,
    later: b.later.length ? { label: name.later, keys: keys(b.later), run: (until: string) => then(act.later(b.later, until)) } : null,
    giveBack: b.giveBack.length ? { label: name.giveBack, keys: keys(b.giveBack), run: () => then(act.giveBack(b.giveBack)) } : null,
    allow: b.answer.length
      ? { label: name.allow, keys: keys(b.answer), off: unread, run: () => then(act.answer(b.answer, 'approve')) }
      : null,
    deny: b.answer.length
      ? { label: name.deny, keys: keys(b.answer), off: kindsUnknown, run: () => then(act.answer(b.answer, 'reject')) }
      : null,
  };
}

export function BulkItems() {
  const lost = useLost();
  const pick = usePick();
  const b = useBulk();
  if (!pick) return null;
  return (
    <>
      {b.later && <LaterMenu label={b.later.label} onPick={b.later.run} />}
      {b.giveBack && (
        <MenuItem icon={<Undo2 size={14} />} disabled={lost} onClick={b.giveBack.run}>
          {b.giveBack.label}
        </MenuItem>
      )}
      <MenuSeparator />
      <MenuItem onClick={() => pick.clear()}>Clear the selection</MenuItem>
    </>
  );
}

export function BulkButtons() {
  const pick = usePick();
  const b = useBulk();
  const lost = useLost();
  const [pointed, setPointed] = useState<keyof typeof b | null>(null);
  const hinted = (pointed && b[pointed]?.keys.join('|')) || null;
  const setHint = pick?.setHint;
  useEffect(() => {
    setHint?.(hinted ? new Set(hinted.split('|')) : null);
    return () => setHint?.(null);
  }, [hinted, setHint]);
  const hint = (on: keyof typeof b) => ({
    onPointerEnter: () => setPointed(on),
    onPointerLeave: () => setPointed(null),
    onFocus: () => setPointed(on),
    onBlur: () => setPointed(null),
  });
  const none = !b.later && !b.giveBack && !b.allow;
  if (none && !b.discard && !b.markRead) return <span className="px-2 whitespace-nowrap text-muted">No shared action</span>;
  return (
    <>
      {b.discard && (
        <Button variant="primary" icon={<Trash2 />} disabled={lost} {...hint('discard')} onClick={(e) => b.discard?.run(e.currentTarget)}>
          {b.discard.label}
        </Button>
      )}
      {b.markRead && (
        <Button variant="primary" icon={<CheckCheck />} disabled={lost} {...hint('markRead')} onClick={b.markRead.run}>
          {b.markRead.label}
        </Button>
      )}
      {b.later && (
        <Menu
          side="top"
          trigger={
            <Button variant="ghost" disabled={lost} {...hint('later')}>
              <Clock size={14} />
              {b.later.label}
            </Button>
          }
        >
          <LaterItems onPick={b.later.run} />
        </Menu>
      )}
      {b.giveBack && (
        <Button disabled={lost} {...hint('giveBack')} onClick={b.giveBack.run}>
          <Undo2 size={14} />
          {b.giveBack.label}
        </Button>
      )}
      {b.deny && (
        <Button disabled={lost || b.deny.off} {...hint('deny')} onClick={b.deny.run}>
          <X size={14} />
          {b.deny.label}
        </Button>
      )}
      {b.allow && (
        <Button variant="primary" icon={<Check />} disabled={lost || b.allow.off} {...hint('allow')} onClick={b.allow.run}>
          {b.allow.label}
        </Button>
      )}
    </>
  );
}

type RowOpens = { opens: string | null } & Omit<ComponentProps<typeof OpenItems>, 'opens'>;

/** A right-click on a row: its own actions, or, on a row among several picked, what can be done to all of them. */
export function RowMenu({
  row,
  open,
  children,
}: {
  row: Picked;
  /** What the row itself opens, as its click does. */
  open: RowOpens;
  children: ReactNode;
}) {
  const nameOf = useNameOf();
  const pick = usePick();
  const act = useRowActions();
  const lost = useLost();
  const many = !!pick && pick.picked.size > 1 && pick.picked.has(row.key);
  const { p, key } = row;
  const task = p?.task ?? null;
  const later = p ? laterKey(p) : null;
  const who = p?.agent;
  const giveBack = !!p && task !== null && !!viewRow(p)?.my_turn;
  const acts = giveBack || !!later;
  const items = many ? (
    <BulkItems />
  ) : (
    <>
      {open.opens && <OpenItems {...open} opens={open.opens} />}
      {who && open.opens !== chatOf(who) && (
        <SubMenu label={`${nameOf(who)}'s chat`} icon={<MessageSquare size={14} />}>
          <OpenItems opens={chatOf(who)} />
        </SubMenu>
      )}
      {(open.opens || who) && acts && <MenuSeparator />}
      {giveBack && task !== null && (
        <MenuItem icon={<Undo2 size={14} />} disabled={lost} onClick={() => void act.giveBack([{ keys: [key], task }])}>
          Give back
        </MenuItem>
      )}
      {later && <LaterMenu isOff={!!viewRow(p)?.later} onPick={(until) => void act.later([{ keys: [key], later }], until)} />}
    </>
  );
  const none = !many && !open.opens && !who && !acts;
  return (
    <ContextMenu items={items} disabled={none}>
      {children}
    </ContextMenu>
  );
}
