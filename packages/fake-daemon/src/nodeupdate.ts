// The fake daemon's Updates (device.update): a lent machine starts again on the master's build a while later; the master goes to its newest
// release in steps. A press reaches the presser's other online machines too.
import type { AppUpdating, LastAction, Node } from '@handline/contract';
import type { Conn } from '#src/conn.ts';
import { newer, newestOf } from '#src/deviceload.ts';
import { invalidParams, refused } from '#src/errors.ts';
import { FakeActions, lastActionOn } from '#src/actions.ts';
import { MASTER_NODE, MASTER_VERSION, type Lent } from '#src/lentnode.ts';
import { OWNER } from '#src/names.ts';

const PHASES: AppUpdating['phase'][] = ['preparing', 'downloading', 'installing', 'restarting'];
const STEPS = 5;
const HOLD_MS = 20 * 60_000;

function updateOf(value: unknown): AppUpdating | null {
  if (value == null) return null;
  if (typeof value === 'object' && 'phase' in value && Object.keys(value).every((key) => key === 'phase' || key === 'fraction')) {
    const { phase } = value;
    const fraction = 'fraction' in value ? value.fraction : undefined;
    if (phase === 'preparing' || phase === 'downloading' || phase === 'installing' || phase === 'restarting') {
      if (fraction == null) return { phase };
      if (typeof fraction === 'number' && fraction >= 0 && fraction <= 1) return { phase, fraction };
    }
  }
  throw invalidParams('update is {phase: preparing, downloading, installing or restarting, fraction: 0 to 1}', 'update');
}

type MasterHold = {
  /** The release daemon and app must both run. */
  to: string;
  /** The app version at the press; absent with no app. */
  from?: string;
  /** An app was heard in this hold, so it has to be heard on the release; with none the simulation stands for it. */
  withApp: boolean;
  reportedBy?: string;
  /** How far the simulated download is, and the furthest share said in this hold. */
  simulated: number;
  reached?: number;
  /** The furthest phase said or reported in this hold. */
  phase?: AppUpdating['phase'];
  /** The daemon starts again on the release: the app that reported its own update is there. */
  arrive: () => void;
  restarting?: boolean;
  expires: ReturnType<typeof setTimeout>;
};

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
    if (this.hold) return;
    const to = newestOf(rows(), this.master);
    if (!to) throw refused({ gate: 'build', reason: 'it runs the newest version' });
    this.clearFailed(rows(), lent);
    const expires = setTimeout(() => {
      this.hold = null;
      this.actions.end('update', MASTER_NODE, {
        state: 'failed',
        said: `mac did not come back on the new version within ${HOLD_MS / 60_000} minutes.`,
      });
      this.changed();
    }, HOLD_MS).unref();
    const arrive = () => {
      if (this.hold !== hold) return;
      this.master = to;
      this.follow(rows(), lent, OWNER);
      this.settle();
      this.changed();
    };
    const version = this.app?.version;
    const hold: MasterHold = { to, from: version, withApp: !!version, simulated: 0, arrive, expires };
    this.hold = hold;
    this.actions.begin('update', MASTER_NODE, 'preparing');
    const step = (n: number) => {
      if (this.hold !== hold || hold.reportedBy) return;
      hold.simulated = n / STEPS;
      if (!this.app?.update) {
        hold.reached = Math.max(hold.reached ?? 0, hold.simulated);
        hold.phase ??= 'downloading';
      }
      this.actions.count('update', MASTER_NODE, { done: n, of: STEPS });
      if (n === STEPS) return arrive();
      setTimeout(() => step(n + 1), this.restartMs / STEPS).unref();
      this.changed();
    };
    step(0);
  }

  /** Ends the master's hold once daemon and app both run its release; true when it did. */
  private settle(): boolean {
    const hold = this.hold;
    if (!hold || newer(hold.to, this.master) || (hold.withApp && (!this.app || newer(hold.to, this.app.version)))) return false;
    clearTimeout(hold.expires);
    this.hold = null;
    this.actions.end('update', MASTER_NODE, { state: 'done', said: `mac updated to ${hold.to}.` });
    return true;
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
    const settled = this.hold ? this.heardInHold(this.hold, version, update) : false;
    const after = this.masterUpdating();
    if (settled || before?.phase !== after?.phase || before?.fraction !== after?.fraction) this.changed();
  }

  /** An app report during the master's hold; true when it completed the update. */
  private heardInHold(hold: MasterHold, version: string, update: AppUpdating | null): boolean {
    hold.withApp = true;
    if (update) this.actions.stage('update', MASTER_NODE, update.phase);
    // Only the version that was pressed can say it is updating or has stopped: another one is the app installed.
    if (!hold.from || hold.from === version) {
      if (update) hold.reportedBy = version;
      else if (hold.reportedBy === version) {
        clearTimeout(hold.expires);
        this.hold = null;
        this.actions.end('update', MASTER_NODE, { state: 'failed', said: `mac stopped updating and still runs ${version}.` });
        return false;
      }
    }
    if (this.settle()) return true;
    if (hold.reportedBy && !hold.restarting && !newer(hold.to, version)) {
      hold.restarting = true;
      setTimeout(hold.arrive, this.restartMs).unref();
    }
    return false;
  }

  appClosed(conn: Conn): void {
    if (this.app?.conn !== conn) return;
    const { update } = this.app;
    this.app = null;
    if (update) this.changed();
  }

  /** The master's own node.status updating: in a hold neither the phase nor the share goes back, whatever the app counts afresh or
   *  leaves unsaid; silent after installing, it is restarting. */
  masterUpdating(): AppUpdating | null {
    const report = this.app?.update ?? null;
    const hold = this.hold;
    if (!hold) return report;
    const downloading = !hold.reportedBy && hold.simulated < 1;
    const said: AppUpdating = report ?? (downloading ? { phase: 'downloading', fraction: hold.simulated } : { phase: 'preparing' });
    let phase = PHASES[Math.max(PHASES.indexOf(hold.phase ?? 'preparing'), PHASES.indexOf(said.phase))];
    if (!report && phase === 'installing') phase = 'restarting';
    hold.phase = phase;
    const share = phase === 'restarting' ? 1 : said.fraction;
    if (share != null) hold.reached = Math.max(hold.reached ?? 0, share);
    return hold.reached == null ? { phase } : { phase, fraction: hold.reached };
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
