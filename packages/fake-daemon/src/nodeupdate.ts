// The fake daemon's Updates (device.update): a lent machine starts again on the master's build a while later; the master goes to its newest
// release in steps, and then its owner's Macs with no agent at work follow by themselves.
import type { AppUpdating, Node } from '@handline/contract';
import type { Conn } from '#src/conn.ts';
import { newestOf } from '#src/deviceload.ts';
import { invalidParams, refused } from '#src/errors.ts';
import { MASTER_VERSION, type Lent } from '#src/lentnode.ts';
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

  constructor(changed: () => void) {
    this.changed = changed;
  }

  /** device.update of a lent node: refused while it is offline, on the master's build or starting again; else it starts again on it. */
  start(n: { node: string; row: Lent }): void {
    if (n.row.online === false) throw refused({ gate: 'build', reason: 'it is offline' });
    if ((n.row.version ?? MASTER_VERSION) === this.master)
      throw refused({ gate: 'build', reason: "it already runs the main computer's build" });
    if (this.waits.has(n.node)) throw refused({ gate: 'build', reason: "it is starting again on the main computer's build" });
    this.waits.set(n.node, () => (n.row = { ...n.row, version: this.master }));
    setTimeout(() => this.back(n.node), this.restartMs).unref();
    this.changed();
  }

  /** device.update of the master: it downloads its newest release in steps and runs it; then `lent`'s machines of `rows` follow. */
  startMaster(rows: () => Node[], lent: Map<string, { node: string; row: Lent }>): void {
    const to = newestOf(rows(), this.master);
    if (!to) throw refused({ gate: 'build', reason: 'it runs the newest version' });
    if (this.hold) return;
    const expires = setTimeout(() => {
      this.hold = null;
      if (!this.app?.update) this.changed();
    }, HOLD_MS).unref();
    const hold: MasterHold = { appVersion: this.app?.version, fraction: 0, expires };
    this.hold = hold;
    const step = (n: number) => {
      if (this.hold !== hold || hold.reportedBy) return;
      hold.fraction = n / STEPS;
      if (n === STEPS) {
        clearTimeout(hold.expires);
        this.hold = null;
        this.master = to;
        this.follow(rows(), lent);
      } else setTimeout(() => step(n + 1), this.restartMs / STEPS).unref();
      this.changed();
    };
    step(0);
  }

  /** The owner's machines behind the master start on its build by themselves: those online with no agent at work. */
  private follow(rows: Node[], lent: Map<string, { node: string; row: Lent }>): void {
    for (const row of rows) {
      const n = lent.get(row.device ?? '');
      const idle = row.online && !row.agents?.working;
      const behind = !!row.update_to && !row.updating;
      if (n && row.person === OWNER && idle && behind) this.start(n);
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
      } else if (update) hold.reportedBy = version;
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

  /** `node` runs the master's build again: at restartMs, or at once from a test. */
  back(node: string): void {
    const arrive = this.waits.get(node);
    if (!arrive) return;
    this.waits.delete(node);
    arrive();
    this.changed();
  }
}
