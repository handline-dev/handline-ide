// What waits on the person and what they decided, in one read.
import { noNeeds, runOutcome, type ByNeed, type RunOutcome } from '@handline/app-core/shared';
import { verdictWord } from '@handline/app-core/tasks';
import type { LaterAt } from '@handline/app-core/shared';
import type { Proposal, RequestsDecision, RequestsViewRow } from '@handline/client';
import { useFeed } from '#src/data-context.ts';
import { useRead } from '#src/read.ts';
import { sharedValue } from '#src/shared-value.ts';
import { usePendingVerdicts, type PendingVerdict } from '#src/verdict.ts';

/** How many decisions the Decided section reads; Show more asks for ten more, for every cluster at once. */
const decidedLimit = sharedValue(10);
export const showMoreDecided = () => decidedLimit.set(Math.min(200, decidedLimit.get() + 10));

/** The founder's requests as the daemon lays them out, in one read: their turn, the machine's alerts, rows put off, and what they
 * decided. `count`, `by` and `workspaces` are the daemon's counts of the turn, less a verdict on its way. */
export function useRequests() {
  // The daemon's notices and the founder's turns arrive as for_you events, which keep this read current.
  useFeed('for_you');
  const view = useRead('requests.view', { decided_limit: decidedLimit.useValue() }, { keepRows: true });
  const v = view.data;
  // A verdict on its way (held for Undo, then sent): its row shows as decided now, as the task's card does.
  const pending = usePendingVerdicts();
  const givenOf = (p: RequestsViewRow) => (p.task == null ? undefined : pending.get(p.task));
  const rows = v?.turn ?? [];
  const turn = rows.filter((p) => !givenOf(p));
  const given = rows.flatMap((p) => {
    const h = givenOf(p);
    return h ? [decision(p, h)] : [];
  });
  const by: ByNeed = { ...noNeeds(), ...v?.counts.by };
  for (const p of rows) if (givenOf(p) && p.need && p.need !== 'alert' && p.need !== 'running') by[p.need] -= 1;
  const workspaces: Record<string, number> = { ...v?.counts.workspaces };
  for (const p of rows) if (givenOf(p) && p.workspace && workspaces[p.workspace]) workspaces[p.workspace] -= 1;
  return {
    loaded: !!v,
    failed: view.isError,
    retry: view.refetch,
    turn,
    /** Rows about the machine, not questions to the founder: the bar's Alerts. */
    alerts: v?.alerts ?? [],
    /** Runs the founder allowed that still run: listed with their Stop, in no count. */
    running: v?.running ?? [],
    /** Rows put off for later, each with when it comes back. */
    later: (v?.later ?? []).map((p) => ({ p, at: p.later as LaterAt })),
    // An older answer to the same task gives way to the one on its way.
    decided: [...given, ...(v?.decided ?? []).filter((d) => !given.some((g) => g.task?.id === d.task?.id))],
    /** The person's requests whose work goes on, as the daemon says each stands. */
    inProgress: v?.in_progress ?? [],
    /** The founder's ended requests they have not opened, newest end first. */
    ended: v?.ended ?? [],
    decidedMore: v?.decided_more ?? false,
    /** More decisions were asked for and have not come yet. */
    loadingMore: view.isPlaceholderData,
    count: (v?.counts.turn ?? 0) - given.length,
    by,
    /** `count` by workspace key; a workspace missing has none. */
    workspaces,
    /** Rows with something the founder has not opened: the Requests row's dot. */
    unseen: v?.counts.new ?? 0,
  };
}

const decision = (p: RequestsViewRow, h: PendingVerdict): RequestsDecision => ({
  kind: 'task',
  at: h.at,
  task: {
    id: p.task ?? 0,
    title: p.title,
    to: p.agent ?? '',
    state: p.state ?? 'doing',
    decided: { at: h.at, ask: p.ask ?? '', answer: h.said, verdict: h.ok ? 'approved' : 'sent_back' },
  },
  proposal: null,
  warning: null,
  new: false,
});

type DecidedTask = NonNullable<RequestsDecision['task']>;

/** What the person decided on a task, in a line: their verdict on a result with their words, else their answer and what came of it.
 * `write` draws the words as one line. */
export function decidedSaid({ decided, state }: DecidedTask, write: (text: string) => string): { ok?: boolean; line: string } {
  const words = write(decided.answer);
  if (decided.verdict) {
    const ok = decided.verdict === 'approved';
    return { ok, line: [verdictWord(ok), words].filter(Boolean).join(' · ') };
  }
  const after = state === 'done' || state === 'discarded' ? state : 'on it';
  return { line: `You “${words}” → ${after}` };
}

/** What the person answered to a proposal, in a line with its mark: Allowed or Denied and their words; a command that ran says its result. */
export function proposalSaid(p: Proposal, write: (text: string) => string): { mark: RunOutcome['mark']; line: string } | null {
  const end = runOutcome(p);
  if (!end) return null;
  const words = p.note && !p.run?.state ? write(p.note) : '';
  return { mark: end.mark, line: [end.word, words].filter(Boolean).join(' · ') };
}
