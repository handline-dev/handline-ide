// The fake daemon's Updates (device.update): a lent machine starts again on the master's build a while later; the master goes to its newest
// release in steps, and then its owner's Macs with no agent at work follow by themselves.
import type { Node } from '@handline/contract';
import { newestOf } from '#src/deviceload.ts';
import { refused } from '#src/errors.ts';
import { MASTER_VERSION, type Lent } from '#src/lentnode.ts';
import { OWNER } from '#src/names.ts';

const STEPS = 5;

export class FakeNodeUpdate {
  /** How long a machine takes to start again on the master's build. */
  restartMs = 3000;
  /** The version the master runs. */
  master = MASTER_VERSION;
  private waits = new Map<string, () => void>();
  private fraction: number | null = null;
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
    if (this.fraction !== null) return;
    const step = (n: number) => {
      this.fraction = n < STEPS ? n / STEPS : null;
      if (n === STEPS) {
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

  /** The master's own node.status updating. */
  masterUpdating(): { phase: 'downloading'; fraction: number } | null {
    return this.fraction === null ? null : { phase: 'downloading', fraction: this.fraction };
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
