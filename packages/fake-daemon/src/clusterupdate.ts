// The fake daemon's cluster update: what an Update starts (node.status update, a node row's updating) and its end once every machine it
// waits for has come back on the master's build.
import type { Timestamp } from '@handline/contract';
import { refused } from '#src/errors.ts';
import { MASTER_VERSION, type Lent } from '#src/nodelacks.ts';

type Update = { to: string; started: Timestamp; ended: boolean; failed: { node: string; name: string; reason: string }[] };

export class FakeClusterUpdate {
  /** How long a machine takes to start again on the master's build. */
  restartMs = 3000;
  /** How much of its update download the first machine pressed has done (a node row's update_pct); every later one has told none. */
  downloadPct = 40;
  private update: Update | null = null;
  private waits = new Map<string, () => void>();
  private now: () => Timestamp;
  private changed: () => void;

  constructor(now: () => Timestamp, changed: () => void) {
    this.now = now;
    this.changed = changed;
  }

  /** device.update of a lent node: refused while it is offline, on the master's build or starting again; else it goes to `to`. */
  start(n: { node: string; row: Lent }, to: string): void {
    if (n.row.online === false) throw refused({ gate: 'build', reason: 'it is offline' });
    if ((n.row.version ?? MASTER_VERSION) === MASTER_VERSION)
      throw refused({ gate: 'build', reason: "it already runs the master's build" });
    if (this.updating(n.node)) throw refused({ gate: 'build', reason: "it is starting again on the master's build" });
    this.press(to, n.node, () => (n.row = { ...n.row, version: MASTER_VERSION }));
  }

  /** An Update that took `node` to `to`: `arrive` runs once it starts again on it. */
  press(to: string, node: string, arrive: () => void): void {
    if (!this.update || this.update.ended) this.update = { to, started: this.now(), ended: false, failed: [] };
    this.waits.set(node, arrive);
    setTimeout(() => this.back(node), this.restartMs).unref();
    this.changed();
  }

  /** node.status update. */
  status = (): Update | null => (this.update ? structuredClone(this.update) : null);
  /** A node row's updating. */
  updating = (node: string): boolean => this.waits.has(node);
  /** A node row's update_pct: the first machine waited for is mid-download, the others have told none. */
  updatePct = (node: string): number | null => (this.waits.keys().next().value === node ? this.downloadPct : null);

  /** `node` runs the master's build again: at restartMs, or at once from a test. */
  back(node: string): void {
    const arrive = this.waits.get(node);
    if (!arrive) return;
    this.waits.delete(node);
    arrive();
    if (this.waits.size === 0) this.update = null;
    this.changed();
  }
}
