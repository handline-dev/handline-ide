// The pairing codes, device tokens and network doors of the fake daemon: `device.pair` issues a code for a door, `device.redeem` trades it
// for a token through that door, and connection.addresses says which doors listen, as the daemon does: a host listens while a live code or
// a device paired through it names it, so with neither only loopback (never listed) does.
import crypto from 'node:crypto';
import type { Device, LastAction, NetworkAddress, Timestamp } from '@handline/contract';
import { OWNER } from '#src/names.ts';
import { badRequest, Failure, invalidParams, refused } from '#src/errors.ts';
import { FakeSignIn } from '#src/signin.ts';
import { FakeActions } from '#src/actions.ts';

/** The fake's self-made certificate's fingerprint. */
const FAKE_FP = 'f'.repeat(64);
const LAN_IP = '192.168.1.20';
export const TS_IP = '100.101.1.2';
const TS_NAME = 'mac.tail1.ts.net';
const TTL_S = 300;
const REMOVAL_RETAIN_S = 30 * 24 * 60 * 60;
/** What a signed-in master's link adds: its public key and a one-time relay ticket. */
const RELAY_LINK = '&nk=' + 'k'.repeat(43) + '&tk=tk_fake';

/** The fake machine's addresses and the IP each is served on: a name rides on the IP of its door. */
const ADDRESSES: { host: string; kind: NetworkAddress['kind']; iface: string; ip: string; medium?: NetworkAddress['medium'] }[] = [
  { host: LAN_IP, kind: 'lan', iface: 'en0', ip: LAN_IP, medium: 'wifi' },
  { host: TS_IP, kind: 'tailscale', iface: 'utun3', ip: TS_IP },
  { host: TS_NAME, kind: 'tailscale_name', iface: 'utun3', ip: TS_IP },
  { host: 'mac.local', kind: 'mdns', iface: '', ip: LAN_IP },
];
const KINDS = ['ios', 'android', 'web', 'desktop', 'mac', 'server'];
const tailscale = (host: string) => host === TS_IP || host === TS_NAME;

type Accepted = (said: string, extra: Record<string, unknown>) => unknown;

/** A live code: the host its link names and the IP of its door ('' redeems through any), and the pairing device.paired names. */
type Code = { host: string; ip: string; expires: number; pairing: string; person: string; role?: Device['role'] };
type Approval = { person: string; role: Device['role']; key?: string; recover?: string };
type Registration = { id: string; node: string; machine: string };
type PairedToken = {
  id: string;
  node: string;
  machine: string;
  name: string;
  person: string;
  role?: Device['role'];
  approval?: { key: string; node: string; used: boolean };
  registration?: Registration;
  /** An iPhone or Android device: it keeps every door open and is told them. */
  phone: boolean;
  /** Its token has come in a hello. */
  heard?: boolean;
};
export type RemovalActor = { person: string; name: string };
type Removal = { device: PairedToken; by: string; at: number };

function sameMachine(first: Pick<PairedToken, 'node' | 'machine'>, second: Pick<PairedToken, 'node' | 'machine'>): boolean {
  if (first.machine && first.machine === second.machine) return true;
  const compatibleMachines = !first.machine || !second.machine;
  return !!first.node && first.node === second.node && compatibleMachines;
}

export function pairingShape(p: Record<string, unknown>) {
  const kind = KINDS.includes(p.kind as never) ? (p.kind as Device['kind']) : null;
  const node = typeof p.node === 'string' ? p.node : '';
  if ((kind === 'mac' || kind === 'server') !== Boolean(node) || node.length > 64 || /[^A-Za-z0-9_-]/.test(node))
    throw invalidParams("node is the machine's node id, given by a mac or a server and by nothing else", 'node');
  return { kind, node };
}

export class FakePairing {
  /** The paired device a page on this machine is, for a page away from the master; '' for the master's own. */
  here = '';
  private codes = new Map<string, Code>();
  private tokens = new Map<string, PairedToken>();
  private removals = new Map<string, Removal>();
  /** The host each device was paired on, by device id. */
  private paired = new Map<string, string>();

  private now: () => Date;
  readonly signin: FakeSignIn;
  /** The pairings, each a long action of its code. */
  private readonly actions: FakeActions;
  /** Told when a pairing began or ended (device.pairing_changed). */
  changed: () => void = () => {};

  constructor(now: () => Date) {
    this.now = now;
    this.signin = new FakeSignIn(now);
    this.actions = new FakeActions(() => Math.floor(this.now().getTime() / 1000));
  }

  /** The last pairing, as devices.list carries it: a code that ran out unused has ended failed. */
  lastPairing() {
    const now = this.now().getTime();
    for (const [, c] of this.codes) {
      if (c.expires <= now) this.actions.end('pair', c.pairing, { state: 'failed', said: 'No device used the code before it ran out.' });
    }
    return this.actions.newest('pair');
  }

  /** A pairing that has already failed, as a seed shows it. */
  failedTry(said: string): void {
    this.actions.begin('pair', `seed-${said}`, 'waiting');
    this.actions.end('pair', `seed-${said}`, { state: 'failed', said });
  }

  /** devices.list's last_pairing, none before the first. */
  listed(): { last_pairing?: LastAction } {
    const last = this.lastPairing();
    return last ? { last_pairing: last } : {};
  }

  /** device.redeem_failed: the device could not use its live code, which is dropped; a code that is none is refused as a wrong one. */
  giveUp(code: unknown, reason: unknown): Record<string, never> {
    if (typeof code !== 'string') throw badRequest('code is a string', 'code');
    if (typeof reason !== 'string' || !reason.trim()) throw badRequest('reason is why the device could not join, a string', 'reason');
    const key = code.trim().toUpperCase();
    const c = this.codes.get(key);
    if (!c || c.expires <= this.now().getTime())
      throw refused({ gate: 'pairing_code', reason: 'This link is no longer valid: make a new one on the other Mac (Connect a device)' });
    this.codes.delete(key);
    const line = reason.replace(/\s+/g, ' ').trim();
    this.actions.end('pair', c.pairing, {
      state: 'failed',
      said: `The device could not join: ${line.length > 300 ? line.slice(0, 300) + '…' : line}`,
    });
    this.changed();
    return {};
  }

  /** A one-time code on no door, for a test or a dev link: it redeems through any. */
  issueCode(): string {
    return this.code({ host: '', ip: '', ttlS: TTL_S }).code;
  }

  private code({
    host,
    ip,
    ttlS,
    person = OWNER,
    role,
  }: {
    host: string;
    ip: string;
    ttlS: number;
    person?: string;
    role?: Device['role'];
  }) {
    const alphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'; // the Go daemon's, so a code looks the same
    const code = Array.from(crypto.randomBytes(16), (b, i) => (i && i % 4 === 0 ? '-' : '') + alphabet[b % alphabet.length]).join('');
    const c = {
      host,
      ip,
      expires: this.now().getTime() + ttlS * 1000,
      pairing: 'pair_' + crypto.randomBytes(6).toString('hex'),
      person,
      role,
    };
    this.codes.set(code, c);
    this.actions.begin('pair', c.pairing, 'waiting');
    this.changed();
    return { code, ...c };
  }

  knows(token: unknown): boolean {
    return typeof token === 'string' && this.tokens.has(token);
  }

  forgetCodesOf(person: string): void {
    for (const [code, pairing] of this.codes) if (pairing.person === person) this.codes.delete(code);
  }

  unpaired(token: unknown) {
    const removal = typeof token === 'string' ? this.removals.get(token) : undefined;
    const current = removal && removal.at > this.removalCutoff();
    return new Failure('refused', 'refused', {
      gate: 'unpaired',
      reason: 'not paired',
      ...(current && { removed: true, by: removal.by, at: removal.at }),
    });
  }

  private removalCutoff(): number {
    return Math.floor(this.now().getTime() / 1000) - REMOVAL_RETAIN_S;
  }

  hello(token: unknown) {
    const paired = typeof token === 'string' ? this.tokens.get(token) : undefined;
    if (paired) paired.heard = true;
    if (paired?.approval) paired.approval.used = true;
    return paired;
  }

  approvalFor(key: string) {
    for (const { id, person, approval } of this.tokens.values()) {
      if (approval?.key === key) return { id, person, ...approval };
    }
    return undefined;
  }

  hasDevice(id: string): boolean {
    return [...this.tokens.values()].some((device) => device.id === id);
  }

  registeredDevices() {
    return [...this.tokens.values()]
      .reverse()
      .flatMap((device) => (device.registration ? [{ ...device, registration: device.registration }] : []));
  }

  hasApprovedNode(node: string): boolean {
    return [...this.tokens.values()].some((device) => device.approval?.node === node);
  }

  /** A revoked device names its host no more, and its token says hello no more. */
  forget(device: unknown, remover?: RemovalActor): void {
    if (typeof device !== 'string') return;
    this.paired.delete(device);
    for (const [token, paired] of this.tokens) {
      if (paired.id !== device) continue;
      if (remover && remover.person !== paired.person) {
        this.removals.set(token, { device: paired, by: remover.name, at: Math.floor(this.now().getTime() / 1000) });
      }
      this.tokens.delete(token);
    }
    const cutoff = this.removalCutoff();
    for (const [token, removal] of this.removals) if (removal.at <= cutoff) this.removals.delete(token);
  }

  /** A new proof for the same device makes the old removal irrelevant. */
  private clearRemoval(paired: Pick<PairedToken, 'id' | 'person' | 'node' | 'machine' | 'registration'>, replaces: unknown): void {
    for (const [token, { device }] of this.removals) {
      const sameAccountDevice = paired.registration && paired.registration.id === device.registration?.id;
      const sameDevice = (paired.id === device.id || replaces === device.id) && paired.person === device.person;
      if (sameDevice || sameAccountDevice || sameMachine(paired, device)) this.removals.delete(token);
    }
  }

  /** connection.addresses' rows: with network_addresses unset (null) a host listens while a live code or a paired device names it, the
   * Tailscale IP and name together; set, its hosts and the pick (the Tailscale name) do, and none when it is empty. */
  addresses(chosen: string[] | null): NetworkAddress[] {
    const now = this.now().getTime();
    const demand = new Set([...[...this.codes.values()].filter((c) => c.expires > now).map((c) => c.host), ...this.paired.values()]);
    if ([...this.tokens.values()].some((d) => d.phone)) for (const a of ADDRESSES) demand.add(a.host);
    const listening = (host: string) =>
      chosen
        ? chosen.length > 0 && (host === TS_NAME || chosen.includes(host))
        : demand.has(host) || (tailscale(host) && (demand.has(TS_IP) || demand.has(TS_NAME)));
    return ADDRESSES.map((a) => ({
      host: a.host,
      kind: a.kind,
      interface: a.iface,
      medium: a.medium ?? null,
      listening: listening(a.host),
      encryption: a.kind === 'lan' || a.kind === 'mdns' ? 'tls' : 'none',
    }));
  }

  /** A test's doors, as a main computer that moved serves them; null for the fake's own. */
  moved: { addrs: string[]; fp: string } | null = null;

  /** What a master_door notice carries. The fake's own is the pick's door alone: the daemon serves the Tailscale IP under the same
   * name, and the other doors pin another certificate. None while that door is shut. */
  doorList(chosen: string[] | null): { addrs: string[]; fp: string } {
    if (this.moved) return this.moved;
    const open = this.addresses(chosen).some((a) => a.host === TS_NAME && a.listening);
    return { addrs: open ? [`${TS_NAME}:7443`] : [], fp: '' };
  }

  /** host, one of connection.addresses, names that address's door in place of the pick (the Tailscale name), which opens for it while
   * network_addresses is unset; one not listed, or with network_addresses set one not served, is refused. ttl_s, 1 to 600 seconds, is
   * the code's life, 300 when absent, as the daemon takes it. */
  pair({
    accepted,
    host,
    chosen,
    ttl,
    person,
    role,
  }: {
    accepted: Accepted;
    host: unknown;
    chosen: string[] | null;
    ttl?: unknown;
    person: string;
    role?: Device['role'];
  }): unknown {
    let ttlS = TTL_S;
    if (ttl !== undefined) {
      if (typeof ttl !== 'number' || !Number.isInteger(ttl) || ttl < 1 || ttl > 600)
        throw invalidParams('ttl_s is a whole number of seconds from 1 to 600', 'ttl_s');
      ttlS = ttl;
    }
    let door = { host: TS_NAME, scheme: 'https', fp: '' }; // Tailscale's own certificate: no fingerprint to pin
    if (host !== undefined && host !== null) {
      if (typeof host !== 'string' || host === '') throw badRequest('host is one of connection.addresses', 'host');
      const a = ADDRESSES.find((x) => x.host === host);
      if (!a || (chosen && !this.addresses(chosen).some((x) => x.host === host && x.listening)))
        throw refused({ gate: 'network', reason: `no door can serve ${host}` });
      // a self-made certificate on Wi-Fi rides with its fingerprint; the Tailscale IP is named by its MagicDNS name, as the daemon does
      if (a.kind === 'lan' || a.kind === 'mdns') door = { host, scheme: 'https', fp: FAKE_FP };
    }
    const ip = ADDRESSES.find((address) => address.host === door.host)!.ip;
    const c = this.code({ host: door.host, ip, ttlS, person, role });
    const relay = this.signin.status().state === 'signed_in';
    return accepted('Pairing code made.', {
      code: c.code,
      pairing: c.pairing,
      expires_at: new Date(c.expires).toISOString(),
      expires_in_s: ttlS,
      fingerprint: door.fp,
      web_link: `${door.scheme}://${door.host}:7443/#pair=${c.code}${door.fp ? `&fp=${door.fp}` : ''}${relay ? RELAY_LINK : ''}`,
      relay,
      candidates: [`${door.host}:7443`],
    });
  }

  /** Trades a code for a token through door, the IP the caller came in on ('' for the local socket): a code that is wrong, expired or
   * made for another door is refused alike. */
  redeem(
    p: Record<string, unknown>,
    door: string,
    { at, approval, registration }: { at: Timestamp; approval?: Approval; registration?: Registration },
  ) {
    if (typeof p.code !== 'string') throw badRequest('code is a string', 'code');
    if (typeof p.name !== 'string' || p.name === '') throw badRequest("name is the device's name, a string", 'name');
    const { kind, node: requestedNode } = pairingShape(p);
    const key = p.code.trim().toUpperCase();
    const c = this.codes.get(key);
    if (!c || c.expires <= this.now().getTime() || (door && c.ip && door !== c.ip))
      throw refused({ gate: 'pairing_code', reason: 'This link is no longer valid: make a new one on the other Mac (Connect a device)' });
    this.codes.delete(key);
    this.actions.end('pair', c.pairing, { state: 'done', said: `${p.name} joined.` });
    this.changed();
    const token = 'hld_' + crypto.randomBytes(32).toString('hex');
    const person = approval?.person ?? c.person;
    const machine = requestedNode && typeof p.machine === 'string' && /^[A-Za-z0-9_-]{1,64}$/.test(p.machine) ? p.machine : '';
    const current = [...this.tokens.values()].filter((device) => device.person === person);
    const previous = approval
      ? current.find((device) => device.id === approval.recover)
      : current.find((device) => sameMachine({ node: requestedNode, machine }, device));
    const id = previous?.id ?? approval?.recover ?? 'dev_' + crypto.randomBytes(6).toString('hex');
    if (previous || approval?.recover) this.forget(id);
    const replaced = previous ? undefined : current.find((device) => device.id === p.replaces && !device.node)?.id;
    if (replaced) this.forget(replaced);
    const name = previous?.name ?? p.name;
    const node = previous?.node || requestedNode;
    const paired: PairedToken = {
      id,
      node,
      machine: registration?.machine || machine || previous?.machine || '',
      name,
      person,
      role: approval?.role ?? c.role,
      approval: approval?.key ? { key: approval.key, node, used: false } : undefined,
      registration: registration ?? previous?.registration,
      phone: kind === 'ios' || kind === 'android',
    };
    this.clearRemoval(
      { id, person, node: requestedNode, machine: registration?.machine || machine, registration },
      previous ? undefined : p.replaces,
    );
    this.tokens.set(token, paired);
    if (c.host) this.paired.set(id, c.host);
    const device: Device = {
      id,
      name,
      role: paired.role ?? 'owner',
      person,
      created: at,
      last_seen: null,
      connected: false,
      push: false,
      kind,
      notices: { replies: true },
    };
    return { token, device, pairing: c.pairing, node: node || null, replaced, rotated: previous?.id };
  }
}
