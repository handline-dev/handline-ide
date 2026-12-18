// The fake daemon's cluster update: what an Update starts (node.status update, a node row's updating) and its end once every machine it
// waits for has come back on the master's build.
import type { Timestamp } from '@handline/contract';
import { refused } from '#src/errors.ts';
import { MASTER_NODE, MASTER_VERSION, type Lent } from '#src/lentnode.ts';

type Update = { to: string; started: Timestamp; ended: boolean; failed: { node: string; name: string; reason: string }[] };

export class FakeClusterUpdate {
  /** How long a machine takes to start again on the master's build. */
  restartMs = 3000;
  /** How much of its update download the first machine pressed has done; every later one has told none. */
  downloadPct = 40;
  /** Above 0, an update plays out (the update2 seed): the machines it waits for download one after another, 10 points each stepMs, and
   * each starts again on the master's build once its download is done, telling none meanwhile. */
  playStepMs = 0;
  private update: Update | null = null;
  private waits = new Map<string, () => void>();
  /** Every machine the update counts (the master and each lent one online at the press), and the most each told of its download since
   * the press. */
  private machines: string[] = [];
  private shares = new Map<string, number>();
  private arrived = new Set<string>();
  private told = new Map<string, number>();
  private playing: ReturnType<typeof setInterval> | undefined;
  private now: () => Timestamp;
  private changed: () => void;
  /** Each lent machine online now, and whether it runs the master's build. */
  private online: () => { node: string; current: boolean }[];

  constructor(now: () => Timestamp, changed: () => void, online: () => { node: string; current: boolean }[]) {
    this.now = now;
    this.changed = changed;
    this.online = online;
  }

  /** device.update of a lent node: refused while it is offline, on the master's build or starting again; else it goes to `to`. */
  start(n: { node: string; row: Lent }, to: string): void {
    if (n.row.online === false) throw refused({ gate: 'build', reason: 'it is offline' });
    if ((n.row.version ?? MASTER_VERSION) === MASTER_VERSION)
      throw refused({ gate: 'build', reason: "it already runs the main computer's build" });
    if (this.updating(n.node)) throw refused({ gate: 'build', reason: "it is starting again on the main computer's build" });
    this.press(to, n.node, () => (n.row = { ...n.row, version: MASTER_VERSION }));
  }

  /** An Update that took `node` to `to`: `arrive` runs once it starts again on it. */
  press(to: string, node: string, arrive: () => void): void {
    if (!this.update || this.update.ended) {
      this.update = { to, started: this.now(), ended: false, failed: [] };
      this.machines = [MASTER_NODE, ...this.online().map((n) => n.node)];
      this.shares.clear();
      this.arrived.clear();
      this.told.clear();
    }
    this.waits.set(node, arrive);
    if (this.playStepMs > 0) this.playing ??= setInterval(this.step, this.playStepMs).unref();
    else setTimeout(() => this.back(node), this.restartMs).unref();
    this.changed();
  }

  /** node.status update, with how far it is: a machine on the master's build counts whole, each other by the most of its download it
   * told, and machines says each one's. */
  status = (): (Update & { done: number; total: number; pct: number; machines: { node: string; pct: number }[] }) | null => {
    if (!this.update) return null;
    const current = new Set(this.online().flatMap((n) => (n.current ? [n.node] : [])));
    let done = 0;
    let sum = 0;
    const machines: { node: string; pct: number }[] = [];
    for (const n of this.machines) {
      if (n === MASTER_NODE || (!this.updating(n) && current.has(n))) this.arrived.add(n);
      const share = this.arrived.has(n) ? 100 : Math.max(this.shares.get(n) ?? 0, this.toldPct(n) ?? 0);
      this.shares.set(n, share);
      if (this.arrived.has(n)) done++;
      sum += share;
      machines.push({ node: n, pct: share });
    }
    const total = this.machines.length;
    return { ...structuredClone(this.update), done, total, pct: Math.floor(sum / total), machines };
  };
  /** A node row's updating. */
  updating = (node: string): boolean => this.waits.has(node);
  /** How much of its update download `node` has told: what a playing machine tells; else the first machine waited for is mid-download, the others have
   * told none. */
  private toldPct = (node: string): number | null => {
    if (this.playStepMs > 0) return this.told.get(node) ?? null;
    return this.waits.keys().next().value === node ? this.downloadPct : null;
  };

  /** One step of a playing update: the first machine waited for downloads 10 points more, or starts again once it has all of it. */
  private step = (): void => {
    const node = this.waits.keys().next().value;
    if (node === undefined) {
      clearInterval(this.playing);
      this.playing = undefined;
      return;
    }
    const pct = (this.told.get(node) ?? -10) + 10;
    if (pct > 100) {
      this.told.delete(node);
      this.back(node);
      return;
    }
    this.told.set(node, pct);
    this.changed();
  };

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
