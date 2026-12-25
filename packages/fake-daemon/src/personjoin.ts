import type { TeamMethods } from '@handline/contract';
import type { Conn } from '#src/conn.ts';
import type { CoreHost } from '#src/core.ts';
import { sampleMainKey } from '#src/deviceasks.ts';
import { invalidParams, refused } from '#src/errors.ts';
import { pairingShape } from '#src/pairing.ts';

export function joinPerson(daemon: CoreHost, connection: Conn, params: Record<string, unknown>): TeamMethods['person.join']['result'] {
  const registration = connection.registration;
  const person = connection.network && connection.door === 'relay' && registration && daemon.people.invitedPerson(registration.person);
  if (!registration || !person)
    throw refused({ gate: 'invite', reason: 'This device has no invite to this cluster: open the invite link again' });

  const name = typeof params.device_name === 'string' ? params.device_name.trim() : '';
  if (!name) throw invalidParams('device_name is how this device is listed', 'device_name');
  const { node } = pairingShape(params);
  const machine = node && typeof params.machine === 'string' && /^[A-Za-z0-9_-]{1,64}$/.test(params.machine) ? params.machine : '';
  const registered = daemon.pairing.registeredDevices();
  const previous = registered.find((device) => device.person === person.key && device.registration.id === registration.id);
  if (!previous && daemon.admin.hasPairedDevice(person.key))
    throw refused({
      gate: 'approval',
      reason: 'This account already has a device here. Approve this one from it, or add it with a pairing code from it.',
    });
  // A pairing that has said hello uses its token: the registration alone takes no new one. Only a join whose token never arrived is replaced.
  if (previous?.heard)
    throw refused({
      gate: 'approval',
      reason: 'This device has joined already. Add it again with a pairing code from a paired device, or remove it there and join again.',
    });

  const applyProfile = daemon.people.prepareJoin(person, params);
  const returningMachine =
    previous && node
      ? registered.find(
          ({ person: key, registration: last }) =>
            key === person.key &&
            ((node === last.node && (!last.machine || !machine || machine === last.machine)) || (machine && machine === last.machine)),
        )
      : undefined;
  if (
    node &&
    !returningMachine &&
    (node === daemon.master?.node ||
      daemon.pairing.hasApprovedNode(node) ||
      registered.some(({ registration: last }) => node === last.node || (machine && machine === last.machine)))
  )
    throw refused({ gate: 'already_joined', reason: `${name} has already joined` });
  const pairedNode = returningMachine?.registration.node ?? node;
  const { token, device } = daemon.pairing.redeem(
    { code: daemon.pairing.issueCode(), kind: params.kind, name, node: pairedNode },
    'relay',
    {
      at: daemon.iso(),
      approval: { person: person.key, role: person.role, recover: returningMachine?.id },
      registration: { id: registration.id, node: pairedNode, machine: machine || returningMachine?.registration.machine || '' },
    },
  );
  const replaced = previous && !previous.registration.node && !returningMachine ? previous.id : undefined;
  if (previous && !returningMachine) {
    device.notices = (daemon.admin.device(previous.id) as { notices?: typeof device.notices }).notices ?? device.notices;
  }
  if (replaced) {
    daemon.admin.revoke(replaced);
    daemon.emit('devices', 'device.revoked', { data: { device: replaced } });
  }
  const paired = daemon.admin.join(device);
  const handle = applyProfile();
  const rotated = replaced ?? returningMachine?.id;
  if (rotated) {
    for (const old of daemon.conns) {
      if (old.network && old.caller.device === rotated) old.transport.close();
    }
  }
  daemon.emit('devices', 'device.paired', { data: { ...paired } });
  return {
    accepted: true,
    person: person.key,
    handle,
    token,
    device: device.id,
    node: pairedNode || null,
    relay: { server: 'https://account.example.test', device: registration.id, keys: [sampleMainKey.toString('base64url')] },
  };
}
