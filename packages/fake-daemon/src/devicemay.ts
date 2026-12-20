// devices.list's may: the controls the caller may use on each device, as the live daemon works them out.
import { METHODS, type Device, type Role } from '@handline/contract';
import { mayCall } from '#src/core.ts';
import { OWNER } from '#src/names.ts';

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

/** Only a device's own person (the first owner's when it names none) controls it; any owner updates the main computer and removes
 * any other device. A device with no machine has no Update, Switch or Make main; the main computer is never made main or removed. */
export function mayOf(d: Device, a: Asker, machine: boolean): Control[] {
  const main = !!d.master;
  const has: Record<Control, boolean> = { update: machine, switch: machine, rename: true, make_main: machine && !main, remove: !main };
  const mine = a.person === (d.person ?? OWNER);
  const owner = a.role === 'owner' || (a.role === 'agent' && a.person === OWNER);
  const allows = (c: Control) => mine || (c === 'update' && owner && main) || (c === 'remove' && owner);
  return CONTROLS.filter(([c, method]) => has[c] && mayCall(a.role, METHODS[method].role) && allows(c)).map(([c]) => c);
}
