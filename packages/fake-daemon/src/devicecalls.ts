// The fake daemon's device writes: update, make master, rename, notices and revoke, on the devices and lent machines the admin surface keeps.
import type { Device } from '@handline/contract';
import { Failure, badRequest, refused } from '#src/errors.ts';
import type { Lent } from '#src/lentnode.ts';
import { OWNER } from '#src/names.ts';
import type { FakePairing } from '#src/pairing.ts';

type Accepted = (said: string) => unknown;

/** What the device writes change (the devices, their lent machines' nodes by device id, the pairing that forgets a revoked one) and
 * how they answer. */
export type DeviceHost = {
  devices: Device[];
  lent: Map<string, { node: string; row: Lent }>;
  pairing: FakePairing;
  accepted: Accepted;
  /** device.update of the lent machine. */
  update: (n: { node: string; row: Lent }) => void;
  /** device.update of the master's own. */
  updateMaster: () => void;
};

/** device.update, device.make_master, device.rename, device.notices (`device` is the caller's own) and device.revoke. */
export function deviceCall(host: DeviceHost, method: string, p: Record<string, unknown>): unknown {
  const { accepted } = host;
  switch (method) {
    case 'device.update': {
      if (p.device === 'd-master') {
        host.updateMaster();
        return accepted('Updating.');
      }
      const n = host.lent.get(String(p.device));
      if (!n) throw badRequest('no such device', 'device');
      const dev = host.devices.find((d) => d.id === p.device);
      if (dev?.person !== OWNER) throw refused({ gate: 'person', reason: 'only its own person updates it' });
      host.update(n);
      return accepted('Updating.');
    }
    case 'device.make_master': {
      const n = host.lent.get(String(p.device));
      if (!n) throw refused({ gate: 'kind', reason: 'only a Mac or a server that joined can be made the main computer' });
      const dev = host.devices.find((d) => d.id === p.device);
      if (dev?.person !== OWNER) throw refused({ gate: 'person', reason: 'only the person whose device it is makes it the main computer' });
      if (n.row.online === false) throw refused({ gate: 'node', reason: 'it is not linked to this main computer now' });
      // The fake keeps its master: a move is the daemon's, tested in clustertest.
      return accepted('Taking over.');
    }
    case 'device.rename': {
      const name = String(p.name ?? '').trim();
      // eslint-disable-next-line no-control-regex
      if (!name || [...name].length > 40 || /[\u0000-\u001f\u007f]/.test(name))
        throw badRequest('name is one line of 1 to 40 characters', 'name');
      const named = host.devices.filter((d) => d.name === p.device);
      const dev = host.devices.find((d) => d.id === p.device) ?? (named.length === 1 ? named[0] : undefined);
      if (!dev) throw new Failure('not_found', `no such device: ${String(p.device)}`, { what: 'device' });
      if ((dev.person ?? OWNER) !== OWNER) throw refused({ gate: 'person', reason: 'only the person whose device it is renames it' });
      if (host.devices.some((d) => d !== dev && d.name.toLowerCase() === name.toLowerCase()))
        throw refused({ gate: 'name', reason: `Another device is called ${name}` });
      dev.name = name;
      return accepted('Renamed.');
    }
    case 'device.notices': {
      if (!p.device)
        throw refused({ gate: 'device', reason: "device.notices is a paired device's own call: this connection is no device" });
      for (const k of ['waiting', 'replies']) if (k in p && typeof p[k] !== 'boolean') throw badRequest(`${k} is true or false`, k);
      const { waiting, replies } = p as { waiting?: boolean; replies?: boolean };
      if (waiting === undefined && replies === undefined) throw badRequest('give waiting, replies or both', 'waiting');
      const dev = host.devices.find((d) => d.id === p.device);
      if (!dev) throw new Failure('not_found', `no such device: ${String(p.device)}`, { what: 'device' });
      dev.notices = { waiting: waiting ?? dev.notices?.waiting ?? true, replies: replies ?? dev.notices?.replies ?? true };
      return accepted('Saved.');
    }
    case 'device.revoke':
      if (!host.devices.some((d) => d.id === p.device)) throw badRequest('no such device', 'device');
      host.pairing.forget(p.device);
      host.lent.delete(String(p.device));
      host.devices.splice(
        host.devices.findIndex((d) => d.id === p.device),
        1,
      );
      return accepted('Revoked.');
    default:
      throw new Failure('refused', `the fake daemon does not serve ${method}`, { reason: 'unsupported', gate: 'unsupported' });
  }
}
