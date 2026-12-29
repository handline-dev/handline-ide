// The fake daemon's Updates (device.update): a lent machine starts again on the master's build a while later; the master goes to its newest
// release in steps. A press reaches the presser's other online machines too.
import type { AppUpdating, LastAction, Node } from '@handline/contract';
import type { Conn } from '#src/conn.ts';
import { newestOf } from '#src/deviceload.ts';
import { invalidParams, refused } from '#src/errors.ts';
import { FakeActions, lastActionOn } from '#src/actions.ts';
import { MASTER_NODE, MASTER_VERSION, type Lent } from '#src/lentnode.ts';
import { OWNER } from '#src/names.ts';

const STEPS = 5;
const HOLD_MS = 20 * 60_000;

function updateOf(value: unknown): AppUpdating | null {
  if (value == null) return null;
  if (typeof value === 'object' && 'phase' in value && Object.keys(value).every((key) => key === 'phase' || key === 'fraction')) {
    const { phase } = value;
    const fraction = 'fraction' in value ? value.fraction : undefined;
    if (phase === 'preparing' || phase === 'downloading' || phase === 'installing') {
      if (fraction == null) return { phase };
      if (typeof fraction === 'number' && fraction >= 0 && fraction <= 1) return { phase, fraction };
    }
  }
  throw invalidParams('update is {phase: preparing, downloading or installing, fraction: 0 to 1}', 'update');
}

type MasterHold = { appVersion?: string; reportedBy?: string; fraction: number; expires: ReturnType<typeof setTimeout> };

export class FakeNodeUpdate {
  /** How long a machine takes to start again on the master's build. */
  restartMs = 3000;
  /** The version the master runs. */
  master = MASTER_VERSION;
  private waits = new Map<string, () => void>();
  private hold: MasterHold | null = null;
  private app: { conn: Conn; version: string; update: AppUpdating | null } | null = null;
  private changed: () => void;
  /** The update actions of the machines, by node id. */
  readonly actions: FakeActions;
  /** The name people know a machine by, for what an action says of it. */
  private nameOf: (node: string) => string;

  constructor(changed: () => void, nameOf: (node: string) => string = (n) => n, actions: FakeActions = new FakeActions()) {
    this.changed = changed;
    this.nameOf = nameOf;
    this.actions = actions;
  }

  /** device.update of a lent node: refused while it is offline, on the master's build or starting again; else it starts again on it. */
  start(n: { node: string; row: Lent }): void {
    if (n.row.online === false) throw refused({ gate: 'build', reason: 'it is offline' });
    if ((n.row.version ?? MASTER_VERSION) === this.master)
      throw refused({ gate: 'build', reason: "it already runs the main computer's build" });
    if (this.waits.has(n.node)) throw refused({ gate: 'build', reason: "it is starting again on the main computer's build" });
    this.waits.set(n.node, () => (n.row = { ...n.row, version: this.master }));
    this.actions.begin('update', n.node, 'preparing');
    setTimeout(() => this.back(n.node), this.restartMs).unref();
    this.changed();
  }

  /** device.update of the master: it downloads its newest release in steps and runs it; then the presser's machines of `rows` follow. */
  startMaster(rows: () => Node[], lent: Map<string, { node: string; row: Lent }>): void {
    const to = newestOf(rows(), this.master);
    if (!to) throw refused({ gate: 'build', reason: 'it runs the newest version' });
    if (this.hold) return;
    this.clearFailed(rows(), lent);
    const expires = setTimeout(() => {
      this.hold = null;
      this.actions.end('update', MASTER_NODE, {
        state: 'failed',
        said: `mac did not come back on the new version within ${HOLD_MS / 60_000} minutes.`,
      });
      this.changed();
    }, HOLD_MS).unref();
    const hold: MasterHold = { appVersion: this.app?.version, fraction: 0, expires };
    this.hold = hold;
    this.actions.begin('update', MASTER_NODE, 'preparing');
    const step = (n: number) => {
      if (this.hold !== hold || hold.reportedBy) return;
      hold.fraction = n / STEPS;
      this.actions.count('update', MASTER_NODE, { done: n, of: STEPS });
      if (n === STEPS) {
        clearTimeout(hold.expires);
        this.hold = null;
        this.master = to;
        this.actions.end('update', MASTER_NODE, { state: 'done', said: `mac updated to ${to}.` });
        this.follow(rows(), lent, OWNER);
      } else setTimeout(() => step(n + 1), this.restartMs / STEPS).unref();
      this.changed();
    };
    step(0);
  }

  /** The press reaching `person`'s other machines: those online and behind the master start on its build. */
  follow(rows: Node[], lent: Map<string, { node: string; row: Lent }>, person: string): void {
    this.clearFailed(rows, lent);
    for (const row of rows) {
      const n = lent.get(row.device ?? '');
      const behind = row.online && !!row.update_to && !row.updating;
      if (n && row.person === person && behind) this.start(n);
    }
  }

  /** A press reaching the owner's machines hides how their earlier updates failed, offline ones included. */
  private clearFailed(rows: Node[], lent: Map<string, { node: string; row: Lent }>): void {
    for (const row of rows) {
      const n = lent.get(row.device ?? '');
      if (n && row.person === OWNER) this.actions.dismissFailedUpdates(n.node);
    }
  }

  /** The app's report takes over from the simulation. Only a later report can say the app stopped. */
  appReported(conn: Conn, version: string, value: unknown): void {
    const before = this.masterUpdating();
    const update = updateOf(value);
    this.app = { conn, version, update };
    const hold = this.hold;
    if (hold) {
      if ((hold.appVersion && hold.appVersion !== version) || (!update && hold.reportedBy === version)) {
        clearTimeout(hold.expires);
        this.hold = null;
        if (!(hold.appVersion && hold.appVersion !== version))
          this.actions.end('update', MASTER_NODE, { state: 'failed', said: `mac stopped updating and still runs ${version}.` });
      } else if (update) {
        hold.reportedBy = version;
        this.actions.stage('update', MASTER_NODE, update.phase);
      }
    }
    const after = this.masterUpdating();
    if (before?.phase !== after?.phase || before?.fraction !== after?.fraction) this.changed();
  }

  appClosed(conn: Conn): void {
    if (this.app?.conn !== conn) return;
    const { update } = this.app;
    this.app = null;
    if (update) this.changed();
  }

  /** The master's own node.status updating. */
  masterUpdating(): AppUpdating | null {
    if (this.app?.update) return this.app.update;
    if (!this.hold) return null;
    if (this.hold.reportedBy) return { phase: 'preparing' };
    return { phase: 'downloading', fraction: this.hold.fraction };
  }

  /** node.status's updating of `node`: preparing while it starts again on the master's build, else null. */
  updating(node: string): { phase: 'preparing' } | null {
    return this.waits.has(node) ? { phase: 'preparing' } : null;
  }

  /** A row's last_action: this machine's newest update or make-main, none when it has none. */
  lastActionOn(node: string | undefined): { last_action?: LastAction } {
    return lastActionOn(this.actions, node);
  }

  /** device.make_master of a lent machine: the fake keeps its master, so the move fails; with `took` it ends done, took() run first. */
  makeMain(node: string, took?: () => void): void {
    if (this.actions.running('make_main', node))
      throw refused({ gate: 'state', reason: 'a machine is being made the main computer already' });
    this.actions.begin('make_main', node, 'taking over');
    setTimeout(() => {
      took?.();
      this.actions.end(
        'make_main',
        node,
        took
          ? { state: 'done', said: `${this.nameOf(node)} is the main computer now.` }
          : { state: 'failed', said: `${this.nameOf(node)} did not take over as the main computer, so this one stays it.` },
      );
      this.changed();
    }, this.restartMs).unref();
    this.changed();
  }

  /** `node` runs the master's build again: at restartMs, or at once from a test. */
  back(node: string): void {
    const arrive = this.waits.get(node);
    if (!arrive) return;
    this.waits.delete(node);
    arrive();
    this.actions.end('update', node, { state: 'done', said: `${this.nameOf(node)} updated to ${this.master}.` });
    this.changed();
  }
}
