// The fake daemon's update of a vendor's CLI on a machine (device.update_cli, device.cli_update): one action per machine and vendor, waiting
// while agents of the vendor work there, then updating. A success leaves nothing; a failure keeps the command and the output.
import { METHODS, type Device, type LastAction, type Timestamp } from '@handline/contract';
import type { FakeActions } from '#src/actions.ts';
import { mayCall } from '#src/core.ts';
import { masterDevice } from '#src/deviceload.ts';
import type { Asker } from '#src/devicemay.ts';
import { Failure, badRequest, invalidParams, refused } from '#src/errors.ts';
import { MASTER_NODE, type Lent } from '#src/lentnode.ts';
import { OWNER } from '#src/names.ts';
import { agentNode, type Places } from '#src/agentnode.ts';
import { upOf, type Session } from '#src/session.ts';
import { toolOf } from '#src/toolmodels.ts';

export type CliDevices = {
  devices: Device[];
  lent: Map<string, { node: string; row: Lent }>;
  at: Timestamp;
  asker: Asker;
  /** The agents of the vendor with a turn under way on the node. */
  busy: (node: string, vendor: string) => number;
};

/** How a failed update ended: the reason in one line, the command to run by hand and the last lines of its output. */
export type CliFailure = { said: string; command: string; output: string };

/** The agents of `vendor` with a turn under way on `node`. */
export function busyOn(d: Places & { sessions: Map<string, Session> }, node: string, vendor: string): number {
  return upOf(d.sessions).filter(([, s]) => s.state === 'running' && toolOf(s.fx.model) === vendor && agentNode(s, d) === node).length;
}

export class FakeCliUpdate {
  private failures = new Map<number, CliFailure>();
  private installs = new Set<number>();
  onInstalled: (node: string, vendor: string) => void = () => {};
  private actions: FakeActions;
  private stepMs: () => number;
  private changed: (node: string, vendor: string, updated?: boolean) => void;

  constructor(actions: FakeActions, stepMs: () => number, changed: (node: string, vendor: string, updated?: boolean) => void = () => {}) {
    this.actions = actions;
    this.stepMs = stepMs;
    this.changed = changed;
  }

  call(of: CliDevices, { method, p }: { method: string; p: Record<string, unknown> }, accepted: (said: string) => unknown): unknown {
    const dev = controlled(of, p);
    const vendor = String(p.vendor);
    const node = dev.id === 'd-master' ? MASTER_NODE : of.lent.get(dev.id)?.node;
    if (method === 'device.cli_update') return this.read(node, vendor);
    if (!node) throw refused({ gate: 'kind', reason: 'only a Mac or a server that joined updates its tools from here' });
    if (vendor !== 'claude' && vendor !== 'codex') throw invalidParams('vendor is claude or codex', 'vendor');
    // Offline as node.status says it.
    const offline = dev.id !== 'd-master' && (of.lent.get(dev.id)?.row.online === false || !dev.connected) ? dev.name : null;
    const install = method === 'device.install_cli';
    const row = of.lent.get(dev.id)?.row;
    const hasCapability = dev.id === 'd-master' || row?.cli_installs?.[vendor] === true;
    if (install && (offline || !hasCapability))
      throw refused({ gate: 'state', reason: offline ? 'the device is offline' : 'this device cannot install that tool' });
    const action = this.start({ node, vendor, busy: () => of.busy(node, vendor), offline, install });
    return Object.assign({}, accepted(install ? 'Installing.' : 'Updating.'), { action });
  }

  /** Ends the running update of `vendor` on `node`: at its own time, or at once from a test, which may say how it failed. */
  finish(node: string, vendor: string, failure?: CliFailure): void {
    const subject = `${node}:${vendor}`;
    const row = this.actions.running('cli_update', subject);
    if (!row) return;
    this.actions.end('cli_update', subject, { state: failure ? 'failed' : 'done', said: failure?.said ?? '' });
    if (failure) this.failures.set(row.id, failure);
    else this.actions.dismiss(row.id);
    if (this.installs.delete(row.id) && !failure) this.onInstalled(node, vendor);
    this.changed(node, vendor, !failure);
  }

  private read(node: string | undefined, vendor: string): { action: LastAction | null; command: string; output: string } {
    const action = node ? this.actions.last(`${node}:${vendor}`, 'cli_update') : undefined;
    const failure = action?.state === 'failed' ? this.failures.get(action.id) : undefined;
    return { action: action ?? null, command: failure?.command ?? '', output: failure?.output ?? '' };
  }

  /** `offline` names a machine that cannot be asked, else null. */
  private start({
    node,
    vendor,
    busy,
    offline,
    install,
  }: {
    node: string;
    vendor: string;
    busy: () => number;
    offline: string | null;
    install: boolean;
  }): LastAction {
    const subject = `${node}:${vendor}`;
    if (this.actions.running('cli_update', subject)) throw refused({ gate: 'state', reason: 'The update is under way already.' });
    this.actions.dismissFailedCliUpdates(subject);
    const row = this.actions.begin('cli_update', subject, 'waiting');
    if (install) this.installs.add(row.id);
    this.changed(node, vendor);
    const later = (step: () => void) => {
      // A later update of the same subject has its own timers.
      setTimeout(() => this.actions.running('cli_update', subject) === row && step(), this.stepMs()).unref();
    };
    const update = () => {
      this.actions.stage('cli_update', subject, install ? 'installing' : 'updating');
      this.changed(node, vendor);
      const failure = offline === null ? undefined : { said: `The update could not be asked of ${offline}`, command: '', output: '' };
      later(() => this.finish(node, vendor, failure));
    };
    let lastCount = -1;
    const wait = () => {
      const working = busy();
      if (!working) return update();
      if (working !== lastCount) {
        this.actions.count('cli_update', subject, { done: 0, of: working });
        lastCount = working;
        this.changed(node, vendor);
      }
      later(wait);
    };
    wait();
    return { ...row };
  }

  /** The action carried by node and agent rows. */
  listed(node: string, vendor: string): LastAction | undefined {
    return this.actions.last(`${node}:${vendor}`, 'cli_update');
  }
}

/** The device `p.device` names (its id, or its name when one device has it) when the caller may update it. */
function controlled({ devices, lent, at, asker }: CliDevices, p: Record<string, unknown>): Device {
  if (!p.device || !p.vendor) throw badRequest('device and vendor are strings', 'device');
  const all = [masterDevice(at), ...devices];
  const named = all.filter((d) => d.name === p.device);
  const dev =
    all.find((d) => d.id === p.device) ??
    all.find((d) => (d.id === 'd-master' ? MASTER_NODE : lent.get(d.id)?.node) === p.device) ??
    (named.length === 1 ? named[0] : undefined);
  if (!dev) throw new Failure('not_found', `no such device: ${String(p.device)}`, { what: 'device' });
  if (!mayCall(asker.role, METHODS['device.update'].role) || asker.person !== (dev.person ?? OWNER))
    throw refused({ gate: 'person', reason: 'only the person whose device it is updates its tools' });
  return dev;
}
