// The fake daemon's asks to share a device and an owner's answer to them.
import { Failure, refused, settled } from '#src/errors.ts';
import type { Call, ModuleHost } from '#src/modules.ts';

/** device.share_asks and device.share_decide: the asks to share a device, and an owner's answer in the app. An agent is refused. */
export function shareAsks({ d, c, method, p, ok }: Call, tellHeld: (d: ModuleHost) => void): { value: unknown } | null {
  if (method === 'device.share_asks') {
    const lent = [...d.admin.lent];
    const asks = d.admin.shares.waiting().flatMap(([node, ask]) => {
      const id = lent.find(([, l]) => l.node === node)?.[0];
      return id ? [{ device: id, name: String(d.admin.device(id).name), person: ask.by, at: ask.at }] : [];
    });
    return { value: { asks } };
  }
  if (method !== 'device.share_decide') return null;
  if (c.caller.kind === 'agent') throw refused({ gate: 'role', reason: 'only an owner in the app approves sharing a device' });
  const node = d.admin.lent.get(String(p.device))?.node;
  if (!node) throw new Failure('not_found', `no such device to share: ${String(p.device)}`, { what: 'device' });
  const ask = d.admin.shares.rowOf(node).share_approval;
  if (ask && ask.state !== 'waiting') {
    const by = d.people.list().people.find((x) => x.key === ask.by)?.display_name;
    const same = ask.state === (p.approve === true ? 'approved' : 'refused');
    throw settled({ outcome: ask.state, same, by, at: Math.floor(Date.parse(ask.at) / 1000) });
  }
  d.admin.shares.decide(node, p.approve === true, c.caller.key);
  d.emit('device_asks', 'device.ask_changed', { agent: c.caller.key });
  d.emit('devices', 'device.changed', { data: d.admin.device(String(p.device)) });
  d.emit('nodes', 'nodes.changed');
  tellHeld(d);
  return { value: ok(p.approve === true ? 'Approved.' : 'Refused.') };
}
