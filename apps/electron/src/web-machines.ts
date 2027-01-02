// Which session a web tab's page loads in: this Mac's own (persist:preview) for a server here, else that machine's, whose loopback
// addresses go through a SOCKS5 forwarder (port-socks.ts) to the cluster master's door (port-tunnel.ts). Keyed by ids, never names.
import type { Duplex } from 'node:stream';
import { createHash } from 'node:crypto';
import { SAME_NETWORK_ONLY } from '@handline/client';
import type { Socks } from '#src/port-socks.ts';

export const PARTITION = 'persist:preview';

/** The id of this Mac's own cluster, as the page names it. */
export const OWN = '';

const safe = (id: string) => id.replace(/[^A-Za-z0-9_-]/g, '_');

/** The session of machine `node` of `cluster`. */
export const partitionOf = (cluster: string, node: string) => `${PARTITION}-${safe(cluster || 'own')}-${safe(node)}`;
export type RunningTarget = { id: string; address: string; port: number };
export const runningPartition = (cluster: string, target: RunningTarget) =>
  `${PARTITION}-running-${createHash('sha256')
    .update(JSON.stringify([cluster, target.id, target.address, target.port]))
    .digest('hex')}`;

/** Only loopback addresses go to the proxy; every other host is direct. Chromium keeps loopback direct under a PAC script, so it
 * takes fixed servers and `<-loopback>`, which takes loopback out of its implicit bypass. */
export const proxyOf = (port: number) => ({
  mode: 'fixed_servers' as const,
  proxyRules: `socks5://127.0.0.1:${port}`,
  proxyBypassRules: '*;<-loopback>',
});

/** What a machine's session must be told: its proxy, its guards, and its storage cleared on leave. */
export interface MachineSession {
  setProxy(c: ReturnType<typeof proxyOf>): Promise<void>;
  clearStorageData(): Promise<void>;
}

export interface MachineDeps {
  /** This Mac's node id in that cluster ('' when not known): the own home's for the own cluster, the engine home's for a joined one. */
  self(cluster: string): string;
  /** Opens `port` on `node` through that cluster's current master. */
  dial(cluster: string, node: string, port: number): Promise<Duplex>;
  dialRunning(cluster: string, target: RunningTarget): Promise<Duplex>;
  listen(dial: (port: number) => Promise<Duplex>): Promise<Socks>;
  /** The session of a partition, its guards set (no permission, downloads) the first time. */
  session(partition: string): MachineSession;
}

interface Machine {
  cluster: string;
  ready: Promise<string>;
  socks: Promise<Socks>;
  /** The last connection was refused because the machine is reached over the relay only. */
  sameNetworkOnly: boolean;
}

export class WebMachines {
  private machines = new Map<string, Machine>();
  private d: MachineDeps;
  constructor(d: MachineDeps) {
    this.d = d;
  }

  /** Whether (cluster, node) is another machine than this Mac. */
  away(cluster: string, node: string): boolean {
    return !!node && node !== this.d.self(cluster);
  }

  /** The partition a page on (cluster, node) loads in, readied before it is answered. */
  route(cluster: string, node: string, running?: RunningTarget): Promise<string> {
    if (!running && !this.away(cluster, node)) return Promise.resolve(PARTITION);
    const partition = running ? runningPartition(cluster, running) : partitionOf(cluster, node);
    const had = this.machines.get(partition);
    if (had) return had.ready;
    const dial = async (port: number) => {
      try {
        if (running && port !== running.port) throw new Error('port is not the recorded listener');
        const up = running ? await this.d.dialRunning(cluster, running) : await this.d.dial(cluster, node, port);
        m.sameNetworkOnly = false;
        return up;
      } catch (e) {
        m.sameNetworkOnly = e instanceof Error && e.message.endsWith(SAME_NETWORK_ONLY); // openPort: "<status>: <the door's line>"
        throw e;
      }
    };
    const socks = this.d.listen(dial);
    const ready = socks.then(async (s) => {
      await this.d.session(partition).setProxy(proxyOf(s.port));
      return partition;
    });
    const m: Machine = { cluster, ready, socks, sameNetworkOnly: false };
    this.machines.set(partition, m);
    ready.catch(() => {
      if (this.machines.get(partition) === m) this.machines.delete(partition);
      void socks.then((s) => s.close()).catch(() => undefined);
    });
    return ready;
  }

  /** Whether pages on (cluster, node) were refused as same network only, at the last connection. */
  sameNetworkOnly(cluster: string, node: string, running?: RunningTarget): boolean {
    const partition = running ? runningPartition(cluster, running) : partitionOf(cluster, node);
    return this.machines.get(partition)?.sameNetworkOnly ?? false;
  }

  /** Whether a web tab's page may load in `partition`: the own one, or a machine's readied one. */
  attachable(partition: string): boolean {
    return partition === PARTITION || this.machines.has(partition);
  }

  /** Clusters left: their machines' forwarders close and their sessions' storage is cleared. */
  keep(clusters: ReadonlySet<string>): void {
    for (const [partition, m] of this.machines) {
      if (m.cluster === OWN || clusters.has(m.cluster)) continue;
      this.machines.delete(partition);
      void m.socks.then((s) => s.close()).catch(() => undefined);
      void this.d
        .session(partition)
        .clearStorageData()
        .catch(() => undefined);
    }
  }
}
