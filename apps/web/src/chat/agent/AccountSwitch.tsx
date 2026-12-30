import { SessionLine } from '#src/chat/SessionLine.tsx';
import { Ring } from '#src/ui/Ring.tsx';
import { clockOrDay } from '@handline/app-core/shared';
import { labelSwitch, moveSteps, stepWaited, switchWords } from '@handline/app-core/usage';
import { useAgents, useWrite } from '@handline/app-data';
import type { TranscriptItem } from '@handline/client';
import { ArrowLeftRight, ArrowRight } from 'lucide-react';
import { Spinner } from '#src/ui/Loading.tsx';
import { useNow } from '@handline/app-react';
import { Facts, HandoffLines } from '#src/chat/CompactionLine.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { AccountName, useAccountLabel } from '#src/usage/AccountName.tsx';

const useSwitch = (agent: string) => useAgents().data?.agents.find((a) => a.key === agent);

/** The turn row's words while the agent saves, switches or starts on a new account; null when it does none. */
export function useSwitchLock(agent: string): string | null {
  const s = useSwitch(agent)?.account_switch;
  const label = useAccountLabel();
  return s ? switchWords(labelSwitch(s, label)) : null;
}

/** A move under way as one ring, a third per finished step, and its title; the current step and how long it has waited on hover.
 * Held on background work, Stop it and move ends the work and moves. Null for a wait. */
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
          <span className={moveNow.isPending ? 'invisible' : ''}>Stop it and move</span>
          {moveNow.isPending && <Spinner size={12} className="absolute inset-0 m-auto" />}
        </button>
      )}
    </span>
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

/** A move in the chat: the account it landed on (and that it began without a handoff note when so); one that could not run is the bar's. */
export function MoveLine({
  at,
  moved,
  note,
}: {
  at: string;
  moved?: TranscriptItem['account_moved'];
  /** The handoff note the session after the move started from: null when none was written, undefined when not loaded. */
  note?: string | null;
}) {
  const label = useAccountLabel();
  if (!moved) return null;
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
