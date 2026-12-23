import { SessionLine } from '#src/chat/SessionLine.tsx';
import { Ring } from '#src/ui/Ring.tsx';
import { Refs } from '#src/ui/refs.tsx';
import { VERBS } from '@handline/app-core/chat';
import { clockTime, clockOrDay } from '@handline/app-core/shared';
import { labelSwitch, moveSteps, roomRows, stepWaited, switchWords, waitLine, type RoomRow } from '@handline/app-core/usage';
import { useAccounts, useAccountsThere, useAgents, useVerbRun, useWrite } from '@handline/app-data';
import type { TranscriptItem } from '@handline/client';
import { ArrowLeftRight, ArrowRight, ArrowRightLeft, Check, ChevronDown, Clock, TriangleAlert } from 'lucide-react';
import { Spinner } from '#src/ui/Loading.tsx';
import { useNow } from '@handline/app-react';
import { useRef } from 'react';
import { Facts, HandoffLines } from '#src/chat/CompactionLine.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { openSettings } from '#src/settings/open.ts';
import { AccountName, useAccountLabel } from '#src/usage/AccountName.tsx';

const useSwitch = (agent: string) => useAgents().data?.agents.find((a) => a.key === agent);

/** The turn row's words while the agent saves, switches or starts on a new account; null when it does none. */
export function useSwitchLock(agent: string): string | null {
  const s = useSwitch(agent)?.account_switch;
  const label = useAccountLabel();
  return s ? switchWords(labelSwitch(s, label)) : null;
}

/** A move under way as one ring, a third per finished step, and its title; the current step and how long it has waited on hover.
 * Held on background work, Move now ends the work and moves. Null for a wait. */
export function MoveSteps({ agent }: { agent: string }) {
  const s = useSwitch(agent)?.account_switch;
  const tick = useNow(1000);
  const moveNow = useWrite('agent.move_now', agent);
  const label = useAccountLabel();
  const m = s ? moveSteps(labelSwitch(s, label)) : null;
  if (!s || !m) return null;
  const n = m.steps.length;
  const step = `${m.at + 1}/${n} ${m.steps[m.at].name} · ${stepWaited(s.since, tick)}`;
  const moveAgentNow = () => moveNow.mutate({ agent, request_id: uuid() });
  return (
    <span className="flex min-w-0 items-center gap-2 text-xs text-muted">
      <span role="status" title={step} aria-label={`${m.title}: ${step}`} className="flex min-w-0 items-center gap-2">
        <span className="grid size-4 shrink-0 place-items-center">
          <Ring value={m.at / n} faint={1 / n} />
        </span>
        <span className="min-w-0 truncate">{m.title}</span>
      </span>
      {m.background && (
        <button
          type="button"
          className="relative shrink-0 rounded px-1 font-medium text-accent hover:bg-hover disabled:opacity-50"
          disabled={moveNow.isPending}
          onClick={moveAgentNow}
        >
          <span className={moveNow.isPending ? 'invisible' : ''}>Move now</span>
          {moveNow.isPending && <Spinner size={12} className="absolute inset-0 m-auto" />}
        </button>
      )}
    </span>
  );
}

/** While the agent waits at its limit: one line with the wait and the account with the most room to switch to now, the others in its
 * menu by the room left in their tighter window; with no other account, the wait, the account's name opening its settings. */
export function SwitchWait({ agent }: { agent: string }) {
  const label = useAccountLabel();
  const a = useSwitch(agent);
  const accounts = useAccountsThere(agent, a?.account_switch?.from);
  const switchNow = useWrite('agent.switch_now', agent);
  const now = useNow();
  const s = a?.account_switch;
  if (s?.phase !== 'waiting') return null;
  const offer = a?.needs_you?.kind === 'switch_offer' ? a.needs_you : null;
  const rows = roomRows(accounts, s.from, offer?.account);
  const go = (account: string) => switchNow.mutate({ agent, account, request_id: uuid() });
  const best = rows.find((r) => !r.current);
  const wait = waitLine(label(s.from), s.until, now);
  const until = s.until ? `${label(s.from)} resets at ${clockTime(s.until)}` : undefined;
  return (
    <div className="mb-2 flex min-w-0 flex-col gap-2 text-sm">
      {!best && (
        <div role="status" className="flex min-h-7 min-w-0 items-center gap-2 px-1 text-muted" title={until}>
          <Clock size={14} className="shrink-0 text-warning-text" />
          <span className="min-w-0 truncate">
            <button
              type="button"
              onClick={() => openSettings({ section: 'accounts', account: s.from })}
              className="text-accent hover:underline"
            >
              {label(s.from)}
            </button>
            {s.until ? ` at its limit · resets ${clockTime(s.until)}` : ' at its limit'}
          </span>
        </div>
      )}
      {/* The wait is not the end: whenever another account is there, the line offers it. */}
      {best && (
        <div role="status" className="flex min-w-0 items-center gap-2 px-1" title={offer?.text ?? until}>
          <Clock size={14} className="shrink-0 text-warning-text" />
          <span className="min-w-0 flex-1 truncate text-muted">{offer?.title ?? wait}</span>
          <SwitchPick rows={rows} pending={switchNow.isPending} go={go} />
        </div>
      )}
    </div>
  );
}

/** The account with the most room as a button, the others in its menu by the room left in their tighter window. */
export function SwitchPick({ rows, pending, go }: { rows: RoomRow[]; pending: boolean; go: (account: string) => void }) {
  const split = useRef<HTMLSpanElement>(null);
  const label = useAccountLabel();
  const best = rows.find((r) => !r.current);
  if (!best) return null;
  return (
    <div className="flex items-center gap-2">
      <span ref={split} className="inline-flex">
        <Button
          variant="primary"
          size="sm"
          icon={<ArrowLeftRight />}
          className="rounded-r-none"
          busy={pending}
          onClick={() => go(best.name)}
        >
          Use account {label(best.name)}
          {best.room !== null && ` · ${best.room}% left`}
        </Button>
        <Menu
          side="top"
          align="start"
          anchor={split}
          trigger={
            <Button
              variant="primary"
              size="sm"
              icon={<ChevronDown />}
              // One control with the busy button beside it, so it keeps its colour too.
              className="rounded-l-none border-l border-accent-fg/30 px-1.5 disabled:bg-accent! disabled:text-accent-fg!"
              disabled={pending}
              aria-label="Other accounts"
            />
          }
        >
          <div className="px-2 pt-1 pb-0.5 text-xs text-muted">Use account…</div>
          {rows.map((r) => (
            <MenuItem
              key={r.name}
              disabled={r.current}
              icon={r.current ? <Check size={14} /> : <ArrowRight size={14} />}
              onClick={() => go(r.name)}
            >
              <span className="flex items-center gap-3">
                <span className={`w-24 truncate ${r.name === best.name ? 'font-semibold' : ''}`}>
                  {label(r.name)}
                  {r.current && ' · now'}
                </span>
                <span className="text-xs whitespace-nowrap text-muted">
                  {r.room === null ? 'no reading yet' : `${r.room}% left${r.resets ? ` · ${r.resets}` : ''}`}
                </span>
              </span>
            </MenuItem>
          ))}
        </Menu>
      </span>
    </div>
  );
}

/** A person's move waiting to run, in the turn's row at the chat's foot: to which account and when, with Move now and Cancel while it
 * waits for the turn to end; once Move now stopped the turn, that it waits for the handoff note. */
export function PendingMove({ agent }: { agent: string }) {
  const label = useAccountLabel();
  const m = useSwitch(agent)?.pending_move;
  const now = useWrite('agent.move_now', agent);
  const cancel = useWrite('agent.move_cancel', agent);
  if (!m) return null;
  const stopping = m.phase === 'stopping';
  const busy = now.isPending || cancel.isPending;
  const link = 'shrink-0 rounded px-1 hover:bg-hover disabled:opacity-50';
  return (
    <div role="status" className="flex h-5 min-w-0 items-center gap-2 text-xs text-muted">
      <ArrowRightLeft size={12} className="shrink-0" />
      <span className="min-w-0 truncate">
        {stopping ? `Switching to account ${label(m.to)}…` : `Moves to ${label(m.to)} after this turn`}
      </span>
      {!stopping && (
        <>
          <button
            type="button"
            className={`${link} font-medium text-accent`}
            disabled={busy}
            aria-busy={now.isPending || undefined}
            onClick={() => now.mutate({ agent, account: m.to, request_id: uuid() })}
          >
            Move now
          </button>
          <button
            type="button"
            className={`${link} text-fg`}
            disabled={busy}
            aria-busy={cancel.isPending || undefined}
            onClick={() => cancel.mutate({ agent, request_id: uuid() })}
          >
            Cancel
          </button>
        </>
      )}
    </div>
  );
}

/** The handoff note of the session a move started: the first such session before the next move. */
export function moveNoteAfter(rows: readonly ({ item: TranscriptItem } | object)[], i: number): string | null | undefined {
  for (let j = i + 1; j < rows.length; j++) {
    const r = rows[j];
    if (!('item' in r)) continue;
    if (r.item.account_moved) return undefined;
    if (r.item.session?.cause === 'move') return r.item.session.handoff_note ?? null;
  }
  return undefined;
}

/** A move in the chat: the account it landed on (and that it began without a handoff note when so), or a kept move that could not run. */
export function MoveLine({
  agent,
  at,
  moved,
  failed,
  note,
}: {
  agent: string;
  at: string;
  moved?: TranscriptItem['account_moved'];
  failed?: TranscriptItem['move_failed'];
  /** The handoff note the session after the move started from: null when none was written, undefined when not loaded. */
  note?: string | null;
}) {
  const label = useAccountLabel();
  // A move that did not run is something to see to: a card, as the chat's other holds are; a move that ran is a line between rules.
  if (!moved) return <MoveFailed agent={agent} at={at} failed={failed} />;
  const m = moved;
  const open = () =>
    void openModal((close) => (
      <ModalFrame title="Account move" onClose={() => close()}>
        <div className="flex flex-col gap-6 pb-1">
          <Facts
            rows={[
              [
                'Accounts',
                <span className="inline-flex items-center gap-2">
                  {m.from ? <AccountName name={m.from} /> : '—'}
                  <ArrowRight aria-label="to" className="size-3.5 text-muted" />
                  <AccountName name={m.to} />
                </span>,
              ],
              ['Why', m.reason || 'Not recorded'],
              ['When', clockOrDay(at)],
              ...(m.resumed ? [['Session', 'Conversation kept'] satisfies [string, string]] : []),
            ]}
          />
          {(note !== undefined || !(m.note_written || m.resumed)) && <HandoffLines text={note ?? null} folded={false} />}
        </div>
      </ModalFrame>
    ));
  return <SessionLine at={at} icon={<ArrowLeftRight size={12} />} why={`Moved to ${label(m.to)}${moveNote(m)}`} onOpen={open} />;
}

/** What the move line adds: a resumed session kept the conversation; a fresh one without the agent's note started from the daemon's record. */
function moveNote(m: NonNullable<TranscriptItem['account_moved']>): string {
  if (m.resumed) return ' · conversation kept';
  return m.note_written ? '' : ' · no handoff note';
}

/** A kept move that could not run, as a card that does not end there: the account with the most room to move to now, the others in its menu. */
function MoveFailed({ agent, at, failed }: { agent: string; at: string; failed?: TranscriptItem['move_failed'] }) {
  const a = useSwitch(agent);
  const accounts = useAccounts().data?.accounts ?? [];
  const label = useAccountLabel();
  const run = useVerbRun(agent);
  // At rest the agent has no account to tell its tool by; the one it did not move to has the same.
  const tool = accounts.find((x) => x.name === failed?.to)?.vendor;
  const there = useAccountsThere(agent, a?.account);
  const rows = roomRows(tool ? there.filter((x) => x.vendor === tool) : there, a?.account ?? '');
  const go = (account: string) => run(VERBS.move, account);
  return (
    <div role="status" title={clockTime(at)} className="my-3 flex items-start gap-2 rounded-lg bg-warning/10 px-3 py-2 text-sm">
      <TriangleAlert size={16} className="mt-0.5 shrink-0 text-warning-text" />
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <div>
          <div className="font-medium">{`Did not move to ${failed?.to ? label(failed.to) : ''}`}</div>
          {failed?.reason && (
            <div className="text-muted">
              <Refs text={failed.reason} />
            </div>
          )}
        </div>
        <SwitchPick rows={rows} pending={false} go={go} />
      </div>
    </div>
  );
}
