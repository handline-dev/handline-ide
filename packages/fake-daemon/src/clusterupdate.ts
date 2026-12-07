// The fake daemon's cluster update: what an Update starts (node.status update, a node row's updating) and its end once every machine it
// waits for has come back on the master's build.
import type { Timestamp } from '@handline/contract';

type Update = { to: string; started: Timestamp; ended: boolean; failed: { node: string; name: string; reason: string }[] };

export class FakeClusterUpdate {
  /** How long a machine takes to start again on the master's build. */
  restartMs = 3000;
  private update: Update | null = null;
  private waits = new Map<string, () => void>();
  private now: () => Timestamp;
  private changed: () => void;

  constructor(now: () => Timestamp, changed: () => void) {
    this.now = now;
    this.changed = changed;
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
