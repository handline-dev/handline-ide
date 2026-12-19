// The fake daemon's Update of a lent machine (device.update): the machine starts again on the master's build a while later.
import { refused } from '#src/errors.ts';
import { MASTER_VERSION, type Lent } from '#src/lentnode.ts';

export class FakeNodeUpdate {
  /** How long a machine takes to start again on the master's build. */
  restartMs = 3000;
  private waits = new Map<string, () => void>();
  private changed: () => void;

  constructor(changed: () => void) {
    this.changed = changed;
  }

  /** device.update of a lent node: refused while it is offline, on the master's build or starting again; else it starts again on it. */
  start(n: { node: string; row: Lent }): void {
    if (n.row.online === false) throw refused({ gate: 'build', reason: 'it is offline' });
    if ((n.row.version ?? MASTER_VERSION) === MASTER_VERSION)
      throw refused({ gate: 'build', reason: "it already runs the main computer's build" });
    if (this.waits.has(n.node)) throw refused({ gate: 'build', reason: "it is starting again on the main computer's build" });
    this.waits.set(n.node, () => (n.row = { ...n.row, version: MASTER_VERSION }));
    setTimeout(() => this.back(n.node), this.restartMs).unref();
    this.changed();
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
