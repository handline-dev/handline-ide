// Where a web tab's tunnel to a cluster's machine goes: the door of that cluster's current master, found the way the shell's own
// connection finds it on each connect, so a moved master is followed, with the device token this Mac holds there.
import os from 'node:os';
import { findMaster, joinedOf, nodeIdOf, type Joined } from '#src/joined.ts';
import { openPort, openRunning, type PortDoor } from '#src/port-tunnel.ts';
import { OWN, type MachineDeps } from '#src/web-machines.ts';

export interface DoorDeps {
  /** This Mac's own home. */
  home: string;
  /** Its daemon's listener (host:port): its loopback door serves the page on the master's own Mac. */
  listen: string | undefined;
  /** The device token the app paired for itself there. */
  token(): string | null;
  /** A joined cluster's engine: what it joined and this Mac's node id and its relay door there. */
  engine(id: string): { joined: Joined; node: string; relay: string | null } | null;
  /** The own home's relay door, once it is a runner; null while its daemon does not run. */
  relay(): string | null;
  find?: typeof findMaster;
}

/** The door of a cluster's master: joined ones by their current master; this Mac's own by its loopback door, or by the master it obeys
 * once it is a runner. */
export async function doorOf(d: DoorDeps, cluster: string): Promise<PortDoor> {
  const find = d.find ?? findMaster;
  const engine = cluster === OWN ? null : d.engine(cluster);
  const joined = cluster === OWN ? joinedOf(os.homedir(), d.home) : (engine?.joined ?? null);
  if (joined) {
    const m = await find(joined, { relay: () => (cluster === OWN ? d.relay() : (d.engine(cluster)?.relay ?? null)) });
    if (!m) throw new Error('The main computer does not answer');
    return { host: m.host, fp: m.fingerprint ?? '', token: joined.master.token };
  }
  if (cluster !== OWN) throw new Error('this Mac has not joined that team');
  const token = d.token();
  if (!d.listen || !token) throw new Error('this Mac is not connected to its own Handline service');
  return { host: `127.0.0.1:${d.listen.slice(d.listen.lastIndexOf(':') + 1)}`, fp: '', token };
}

/** The machine routing's view of this Mac's clusters. A page opens many connections, so the door found is kept for the next one
 * and looked for again when a connection through it fails. */
export function machineDeps(d: DoorDeps, open = openPort): Pick<MachineDeps, 'self' | 'dial' | 'dialRunning'> {
  const found = new Map<string, Promise<PortDoor>>();
  const door = (cluster: string) => {
    let p = found.get(cluster);
    if (!p) {
      p = doorOf(d, cluster);
      found.set(cluster, p);
      const drop = () => found.get(cluster) === p && found.delete(cluster);
      // A relay door is asked for anew each time: its daemon may have stopped, and the master may answer directly.
      p.then((at) => at.host.startsWith('127.0.0.1:') && drop(), drop);
    }
    return p;
  };
  return {
    self: (cluster) => (cluster === OWN ? nodeIdOf(d.home) : (d.engine(cluster)?.node ?? '')),
    dial: async (cluster, node, port) => {
      const kept = found.has(cluster);
      const at = await door(cluster);
      try {
        return await open(at, node, port);
      } catch (e) {
        if (!kept) throw e;
        found.delete(cluster);
        return open(await door(cluster), node, port);
      }
    },
    dialRunning: async (cluster, target) => {
      const kept = found.has(cluster);
      try {
        return await openRunning(await door(cluster), target);
      } catch (e) {
        if (!kept) throw e;
        found.delete(cluster);
        return openRunning(await door(cluster), target);
      }
    },
  };
}
