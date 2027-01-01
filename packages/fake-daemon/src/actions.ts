// The fake daemon's long actions as the daemon keeps them (the `actions` table): each is begun, may be staged, and ends done, cancelled, or failed
// with the whole reason; a list carries its subject's newest one that is not dismissed.
import type { LastAction } from '@handline/contract';
import { nextActionId } from '#src/actioncancel.ts';

export class FakeActions {
  private rows: { row: LastAction; subject: string; dismissed?: boolean }[] = [];
  private now: () => number;

  /** now is unix seconds. */
  constructor(now: () => number = () => Math.floor(Date.now() / 1000)) {
    this.now = now;
  }

  /** Begins an action of `kind` for `subject`; the one already running for it is answered instead, as the daemon's Begin does. */
  begin(kind: LastAction['kind'], subject: string, stage: string): LastAction {
    const running = this.running(kind, subject);
    if (running) return running;
    const row: LastAction = { id: nextActionId(), kind, state: 'running', stage, said: '', started_at: this.now() };
    this.rows.push({ row, subject });
    return row;
  }

  running(kind: LastAction['kind'], subject: string): LastAction | undefined {
    return this.rows.find((r) => r.subject === subject && r.row.kind === kind && r.row.state === 'running')?.row;
  }

  /** The action with this id, ended or not. */
  byId(id: number): LastAction | undefined {
    const row = this.rows.find((r) => r.row.id === id)?.row;
    return row && { ...row };
  }

  /** Records the stage a running action reached. */
  stage(kind: LastAction['kind'], subject: string, stage: string): void {
    const row = this.running(kind, subject);
    if (!row || row.stage === stage) return;
    row.stage = stage;
    delete row.progress; // a count is of its stage, as the daemon keeps it
  }

  /** Records how far a running action has come in its stage: done of of. */
  count(kind: LastAction['kind'], subject: string, progress: { done: number; of: number }): void {
    const row = this.running(kind, subject);
    const { done, of } = progress;
    if (row && of > 0) row.progress = { done: Math.min(Math.max(done, 0), of), of };
  }

  /** Ends the running action of `kind` for `subject`; false when none runs. */
  end(kind: LastAction['kind'], subject: string, outcome: { state: 'done' | 'failed' | 'cancelled'; said: string }): boolean {
    const row = this.running(kind, subject);
    if (!row) return false;
    row.state = outcome.state;
    row.said = outcome.said;
    row.ended_at = this.now();
    delete row.progress;
    return true;
  }

  /** The newest action of any of `kinds` for `subject`, as a list carries it. */
  last(subject: string, ...kinds: LastAction['kind'][]): LastAction | undefined {
    const mine = this.rows.filter((r) => r.subject === subject && kinds.includes(r.row.kind) && !r.dismissed);
    const row = mine.at(-1)?.row;
    return row && { ...row };
  }

  /** action.dismiss: an ended action no longer shows as its subject's last one; 'running' for one still under way, 'none' for no such id. */
  dismiss(id: number): 'done' | 'running' | 'none' {
    const found = this.rows.find((r) => r.row.id === id);
    if (!found) return 'none';
    if (found.row.state === 'running') return 'running';
    found.dismissed = true;
    return 'done';
  }

  /** Hides how earlier updates of `subject` failed, as a press that reaches it does. */
  dismissFailedUpdates(subject: string): void {
    for (const r of this.rows) if (r.subject === subject && r.row.kind === 'update' && r.row.state === 'failed') r.dismissed = true;
  }

  dismissFailedCliUpdates(subject: string): void {
    for (const r of this.rows) if (r.subject === subject && r.row.kind === 'cli_update' && r.row.state === 'failed') r.dismissed = true;
  }

  /** The newest action of `kind`, whatever its subject. */
  newest(kind: LastAction['kind']): LastAction | undefined {
    const row = this.rows.filter((r) => r.row.kind === kind).at(-1)?.row;
    return row && { ...row };
  }
}

/** A row's last_action: its machine's newest update or make-main, none when it has none. */
export function lastActionOn(actions: FakeActions, node: string | undefined): { last_action?: LastAction } {
  const last = node === undefined ? undefined : actions.last(node, 'update', 'make_main');
  return last ? { last_action: last } : {};
}
