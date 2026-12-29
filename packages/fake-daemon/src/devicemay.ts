// devices.list's may: the controls the caller may use on each device, as the live daemon works them out.
import { METHODS, type Device, type Role, type Timestamp } from '@handline/contract';
import { mayCall } from '#src/core.ts';
import { masterDevice } from '#src/deviceload.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { OWNER } from '#src/names.ts';
import type { FakeNodeUpdate } from '#src/nodeupdate.ts';
import type { FakePairing } from '#src/pairing.ts';

type Control = NonNullable<Device['may']>[number];

/** Who asks: the person they are (an agent asks for the owner it works for) and their method role. */
export type Asker = { person: string; role: Role };

const CONTROLS: [Control, keyof typeof METHODS][] = [
  ['update', 'device.update'],
  ['switch', 'setting.set'],
  ['rename', 'device.rename'],
  ['make_main', 'device.make_master'],
  ['remove', 'device.revoke'],
];

/** Only a device's own person (the first owner's when it names none) controls it; any owner removes any device but the main one. A device with no machine has no Update, Switch or Make main; the main computer is never made main or removed. */
export function mayOf(d: Device, a: Asker, machine: boolean): Control[] {
  const main = !!d.master;
  const has: Record<Control, boolean> = { update: machine, switch: machine, rename: true, make_main: machine && !main, remove: !main };
  const mine = a.person === (d.person ?? OWNER);
  const owner = a.role === 'owner' || (a.role === 'agent' && a.person === OWNER);
  const allows = (c: Control) => mine || (c === 'remove' && owner);
  return CONTROLS.filter(([c, method]) => has[c] && mayCall(a.role, METHODS[method].role) && allows(c)).map(([c]) => c);
}

/** devices.list: each device with what its caller may do on it and its machine's last update or make-main, and, for the owner only, the last pairing. */
export function deviceList(
  of: {
    devices: Device[];
    lent: Map<string, { node: string }>;
    at: Timestamp;
    asker: Asker;
    shareOf: (node: string) => Pick<Device, 'share_approval'>;
  },
  updates: FakeNodeUpdate,
  pairing: FakePairing,
) {
  return {
    devices: [masterDevice(of.at), ...of.devices].map((d) => ({
      ...d,
      may: mayOf(d, of.asker, !!d.master || of.lent.has(d.id)),
      ...(of.lent.has(d.id) ? of.shareOf(of.lent.get(d.id)!.node) : {}),
      ...updates.lastActionOn(d.id === 'd-master' ? MASTER_NODE : of.lent.get(d.id)?.node),
    })),
    ...(of.asker.role === 'owner' ? pairing.listed() : {}),
  };
}
