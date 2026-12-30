// The fake daemon's device writes: update, make master, rename, notices and revoke, on the devices and lent machines the admin surface keeps.
import type { Device } from '@handline/contract';
import type { Conn } from '#src/conn.ts';
import type { CoreHost } from '#src/core.ts';
import type { Asker } from '#src/devicemay.ts';
import { Failure, badRequest, invalidParams, orSettledGone, refused } from '#src/errors.ts';
import { MASTER_NODE, type Lent } from '#src/lentnode.ts';
import type { FakeShare } from '#src/share.ts';
import type { FakeNodeUpdate } from '#src/nodeupdate.ts';
import { OWNER } from '#src/names.ts';
import type { Node } from '@handline/contract';
type Accepted = (said: string) => unknown;

/** What the device writes change and how they answer. */
export type DeviceHost = {
  devices: Device[];
  lent: Map<string, { node: string; row: Lent }>;
  accepted: Accepted;
  /** The machines' updates: device.update of a lent machine, and the action device.make_master of it begins. */
  update: Pick<FakeNodeUpdate, 'start' | 'startMaster' | 'makeMain' | 'follow'>;
  /** The lent machines as node.status rows, which a press reaches. */
  rows: () => Node[];
  /** The machines' Shares: one that shares with nobody is not made main, and stop_sharing turns the main computer's off. */
  shares: Pick<FakeShare, 'mode' | 'stop'>;
};

/** An X-Wing public key is 1216 bytes (ML-KEM-768's 1184 and X25519's 32), unpadded base64url. */
const XWING_PUBLIC_KEY_BYTES = 1216;
function isXWingPublicKey(value: unknown): boolean {
  if (typeof value !== 'string' || !/^[A-Za-z0-9_-]+$/.test(value)) return false;
  return Buffer.from(value, 'base64url').length === XWING_PUBLIC_KEY_BYTES && value.length === Math.ceil((XWING_PUBLIC_KEY_BYTES * 4) / 3);
}

const LEVELS = ['everything', 'needs_me', 'nothing', 'custom'];

/** device.update, device.make_master, device.rename, device.notices and device.push_token (`device` is the caller's own). */
export function deviceCall(host: DeviceHost, method: string, p: Record<string, unknown>): unknown {
  const { accepted } = host;
  switch (method) {
    case 'device.update': {
      const { person } = p.asker as Asker;
      const main = p.device === 'd-master'; // no one paired it: it is the first owner's
      const dev = host.devices.find((d) => d.id === p.device);
      if (!main && !dev) throw new Failure('not_found', `no such device: ${String(p.device)}`, { what: 'device' });
      if ((dev?.person ?? OWNER) !== person) throw refused({ gate: 'person', reason: 'only the person whose device it is updates it' });
      if (main) {
        host.update.startMaster(host.rows, host.lent);
        return accepted('Updating.');
      }
      const n = host.lent.get(String(p.device));
      if (!n) throw refused({ gate: 'kind', reason: "only a Mac or a server that joined takes the main computer's build" });
      host.update.start(n);
      host.update.follow(host.rows(), host.lent, person); // the press reaches the presser's other machines
      return accepted('Updating.');
    }
    case 'device.make_master': {
      if (p.stop_sharing !== undefined && typeof p.stop_sharing !== 'boolean')
        throw invalidParams('stop_sharing is true or false', 'stop_sharing');
      if (p.device !== 'd-master' && !host.devices.some((d) => d.id === p.device))
        throw new Failure('not_found', `no such device: ${String(p.device)}`, { what: 'device' });
      const n = host.lent.get(String(p.device));
      if (!n) throw refused({ gate: 'kind', reason: 'only a Mac or a server that joined can be made the main computer' });
      const dev = host.devices.find((d) => d.id === p.device);
      const { person } = p.asker as Asker;
      if ((dev?.person ?? OWNER) !== person)
        throw refused({ gate: 'person', reason: 'only the person whose device it is makes it the main computer' });
      if (p.stop_sharing && person !== OWNER)
        throw refused({ gate: 'person', reason: 'only the person whose device it is stops sharing it' });
      if (n.row.online === false) throw refused({ gate: 'node', reason: 'it is not linked to this main computer now' });
      if (host.shares.mode(n.node) === 'off')
        throw refused({ gate: 'share', reason: 'only a shared device can be the main computer: turn on Share on it first' });
      // The fake keeps its master: a move is the daemon's, tested in clustertest. Only one that also stops sharing takes over, to show it.
      host.update.makeMain(n.node, p.stop_sharing ? () => host.shares.stop(MASTER_NODE, OWNER) : undefined);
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
      if ('waiting' in p)
        throw refused({ gate: 'update', reason: 'This version of the app can no longer set notices. Update the app to use them.' });
      if ('replies' in p && typeof p.replies !== 'boolean') throw badRequest('replies is true or false', 'replies');
      if ('level' in p && !LEVELS.includes(p.level as string))
        throw badRequest('level is everything, needs_me, nothing or custom', 'level');
      if ('every' in p && ![0, 30, 45, 60, 120, 180].includes(p.every as number))
        throw badRequest('every is 0, 30, 45, 60, 120 or 180 minutes', 'every');
      if ('tz' in p && (typeof p.tz !== 'string' || !p.tz)) throw badRequest('tz is an IANA time zone name', 'tz');
      const given = ['replies', 'level', 'kinds', 'every', 'quiet_days', 'quiet_hours', 'tz'].filter((k) => k in p);
      if (!given.length) throw badRequest('give level, kinds, every, quiet_days, quiet_hours, tz or replies', 'level');
      const dev = host.devices.find((d) => d.id === p.device);
      if (!dev) throw new Failure('not_found', `no such device: ${String(p.device)}`, { what: 'device' });
      const now = dev.notices ?? { replies: true };
      const next = { ...now, ...Object.fromEntries(given.map((k) => [k, p[k]])) };
      dev.notices = next;
      return Object.assign({}, accepted('Saved.'), { held: 0 });
    }
    case 'device.push_token': {
      if (!p.device)
        throw refused({ gate: 'device', reason: "device.push_token is a paired device's own call: this connection is no device" });
      if (p.platform !== 'apns') throw invalidParams('platform is apns', 'platform');
      if (typeof p.token !== 'string' || !p.token || p.token.length > 4096) throw invalidParams('token is 1 to 4096 characters', 'token');
      if (p.sandbox !== undefined && typeof p.sandbox !== 'boolean') throw invalidParams('sandbox is true or false', 'sandbox');
      if (p.seal_pub !== undefined && p.seal_pub !== '' && !isXWingPublicKey(p.seal_pub))
        throw invalidParams("seal_pub is the device's X-Wing public key (X25519 with ML-KEM-768), base64url", 'seal_pub');
      const dev = host.devices.find((d) => d.id === p.device);
      if (!dev) throw new Failure('not_found', `no such device: ${String(p.device)}`, { what: 'device' });
      dev.push = true;
      return accepted('Saved.');
    }
    default:
      throw new Failure('refused', `the fake daemon does not serve ${method}`, { reason: 'unsupported', gate: 'unsupported' });
  }
}

/** Revoke a person's active pairing and close its network connections. */
export function revokeDevice(daemon: Pick<CoreHost, 'admin' | 'conns' | 'people' | 'emit'>, connection: Conn, device: unknown): void {
  const person = connection.caller.key;
  const paired = daemon.admin.device(String(device));
  if (connection.role !== 'owner' && paired.person !== person)
    throw refused({ gate: 'person', reason: 'a member revokes only their own devices' });
  const name = daemon.people.list().people.find((row) => row.key === person)?.display_name ?? '';
  orSettledGone('device', device, () => daemon.admin.revoke(device, { person, name }));
  daemon.emit('devices', 'device.revoked', { data: { device } });
  endDeviceConnections(daemon.conns, device, connection);
}

export function endDeviceConnections(connections: ReadonlySet<Conn>, device: unknown, replying?: Conn): void {
  for (const old of connections) {
    if (!old.network || old.caller.device !== device) continue;
    old.paired = false;
    old.role = 'anonymous';
    old.topics = null;
    if (old === replying)
      setImmediate(() => old.transport.close()); // the reply has one more turn to go out
    else old.transport.close();
  }
}
