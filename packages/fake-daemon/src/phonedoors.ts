// As the daemon: a phone sends no heartbeat whose answer would carry the doors, so its connection is sent them in a master_door notice,
// soon after its hello and again whenever they change.
import type { FakeAdmin } from '#src/admin.ts';
import type { Conn } from '#src/conn.ts';
import type { FakePairing } from '#src/pairing.ts';

type Host = {
  conns: ReadonlySet<Conn>;
  pairing: FakePairing;
  admin: FakeAdmin;
  notify(c: Conn, method: string, params: unknown): void;
};

/** A test's main computer moved: the doors it serves now, told to each connected phone. */
export function moveDoors(d: Host, doors: { addrs: string[]; fp: string }): void {
  d.pairing.moved = doors;
  tellPhones(d);
}

export function tellPhones(d: Host): void {
  const phones = [...d.conns].filter((c) => c.doorsTold !== undefined);
  if (!phones.length) return;
  const doors = d.pairing.doorList(d.admin.addresses().network_addresses ?? null);
  if (!doors.addrs.length) return;
  const notice = JSON.stringify(doors);
  for (const c of phones) {
    if (c.doorsTold === notice) continue;
    c.doorsTold = notice;
    d.notify(c, 'master_door', doors);
  }
}
