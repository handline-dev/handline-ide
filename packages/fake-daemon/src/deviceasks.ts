import { createHash, randomBytes } from 'node:crypto';
import type { DeviceAsk, DeviceApprovalGrant } from '@handline/contract';
import { Later, viewerOf, type Conn } from '#src/conn.ts';
import type { FakeDaemon } from '#src/daemon.ts';
import { badRequest, invalidParams, refused } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';

const TTL = 600_000;
const LIMIT = 5;
const joiningMethods = new Set(['device.ask', 'device.ask_reveal', 'device.ask_wait']);
const sampleMainKey = Buffer.alloc(32, 1);
const sampleNewKey = Buffer.alloc(32, 2);

export const isJoiningAsk = (c: Conn, method: string) => c.network && !c.paired && c.door === 'relay' && joiningMethods.has(method);
export const isDeviceAsk = (method: string) => joiningMethods.has(method) || method === 'device.asks' || method === 'device.ask_decide';
export function admitPairing(connection: Conn, method: string, knownToken: boolean): boolean {
  if (!connection.network || connection.paired) return true;
  return method === 'device.redeem' || (method === 'hello' && knownToken) || isJoiningAsk(connection, method);
}

type Outcome = { state: 'approved'; grant: DeviceApprovalGrant } | { state: 'refused' | 'expired' | 'ended' };
type Ask = {
  id: string;
  person: string;
  name: string;
  node: string;
  key: string;
  publicKey: Buffer;
  recover?: string;
  challenge: string;
  commitment: string;
  expires: number;
  code?: string;
  waiting: boolean;
  result: Promise<Outcome>;
  finish: (outcome: Outcome) => void;
};

const startAgain = () => refused({ gate: 'device_ask', reason: 'start a new device approval' });

function bytes(value: unknown, field: string): Buffer {
  if (typeof value === 'string' && /^[\w-]{43}$/.test(value)) {
    const decoded = Buffer.from(value, 'base64url');
    if (decoded.length === 32 && decoded.toString('base64url') === value) return decoded;
  }
  throw invalidParams(`${field} is 32 bytes in unpadded base64url`, field);
}

export class FakeDeviceAsks {
  private readonly daemon: FakeDaemon;
  private open = new Map<string, Ask>();
  private connections = new Map<Conn, Ask>();
  private starts = new Map<string, number[]>();

  constructor(daemon: FakeDaemon) {
    this.daemon = daemon;
  }

  call(c: Conn, method: string, p: Record<string, unknown>): unknown {
    const person = viewerOf(c);
    if (method === 'device.asks') return { asks: this.list(person) };
    if (method === 'device.ask_decide') return this.decide(c, person, p);
    if (!isJoiningAsk(c, method)) throw startAgain();
    if (method === 'device.ask') return this.start(c, p);
    const ask = this.connections.get(c);
    if (!ask || ask.id !== p.ask) throw startAgain();
    if (method === 'device.ask_reveal') return this.reveal(ask, p);
    if (!ask.code || ask.waiting) throw startAgain();
    ask.waiting = true;
    return new Later(ask.result);
  }

  closed(c: Conn): void {
    this.connections.get(c)?.finish({ state: 'ended' });
    this.connections.delete(c);
  }

  private active(person: string): Ask | undefined {
    const ask = this.open.get(person);
    if (ask && ask.expires <= this.daemon.now().getTime()) {
      ask.finish({ state: 'expired' });
      return undefined;
    }
    return ask;
  }

  private recover(person: string, node: string, key: string): string | undefined {
    const previous = this.daemon.pairing.approvalFor(key);
    if (!previous) return undefined;
    if (previous.person !== person || previous.node !== node || previous.used) throw startAgain();
    return previous.id;
  }

  private start(c: Conn, p: Record<string, unknown>) {
    const person = c.caller.key;
    const name = typeof p.name === 'string' ? p.name.trim() : '';
    if (!name || name.length > 256 || /[\r\n\t]/.test(name)) throw badRequest('name is how the new Mac is listed', 'name');
    if (typeof p.node !== 'string' || !/^[A-Za-z0-9_-]{1,64}$/.test(p.node)) throw invalidParams('node is the Mac’s node ID', 'node');
    const commitment = bytes(p.commitment, 'commitment').toString('base64url');
    const publicKey = c.approvalKey === undefined ? sampleNewKey : bytes(c.approvalKey, 'approvalKey');
    // Fixtures without a relay key still model distinct applicants on distinct nodes.
    const key = c.approvalKey ?? `fixture:${p.node}`;
    const approvers = this.daemon.admin.approvers(person);
    if (!approvers.length) throw startAgain();
    const recover = this.recover(person, p.node, key);
    if (this.connections.has(c)) throw startAgain();
    if (this.active(person)) throw refused({ gate: 'ask_open', reason: 'this person already has a device approval open' });
    const now = this.daemon.now().getTime();
    const recent = (this.starts.get(person) ?? []).filter((start) => now - start < TTL);
    if (recent.length >= LIMIT) throw refused({ gate: 'attempt_limit', reason: 'too many device approval requests' });
    this.starts.set(person, [...recent, now]);
    const challenge = randomBytes(32).toString('base64url');
    const id = randomBytes(16).toString('hex');
    const expires = now + TTL;
    let resolveOutcome: (value: Outcome) => void = () => {};
    const outcome = new Promise<Outcome>((resolve) => (resolveOutcome = resolve));
    const timer = setTimeout(() => ask.finish({ state: 'expired' }), TTL).unref();
    const ask: Ask = {
      id,
      person,
      name,
      node: p.node,
      key,
      publicKey,
      recover,
      challenge,
      commitment,
      expires,
      waiting: false,
      result: outcome,
      finish: (value) => {
        if (this.open.get(person) !== ask) return;
        this.open.delete(person);
        clearTimeout(timer);
        resolveOutcome(value);
        if (ask.code) this.changed(person);
      },
    };
    this.open.set(person, ask);
    this.connections.set(c, ask);
    return { ask: id, challenge, expires_at: new Date(expires).toISOString(), approvers };
  }

  private reveal(ask: Ask, p: Record<string, unknown>) {
    if (this.active(ask.person) !== ask || ask.code) throw startAgain();
    try {
      const nonce = bytes(p.nonce, 'nonce');
      const challenge = bytes(p.challenge, 'challenge');
      if (p.challenge !== ask.challenge || createHash('sha256').update(nonce).digest('base64url') !== ask.commitment) throw startAgain();
      const digest = createHash('sha256')
        .update('handline approve v1')
        .update(sampleMainKey)
        .update(ask.publicKey)
        .update(nonce)
        .update(challenge)
        .digest('hex');
      ask.code = String(BigInt(`0x${digest}`) % 1_000_000n).padStart(6, '0');
    } catch {
      ask.finish({ state: 'ended' });
      throw startAgain();
    }
    this.changed(ask.person);
    return { accepted: true };
  }

  private list(person: string): DeviceAsk[] {
    const ask = this.active(person);
    return ask?.code
      ? [{ id: ask.id, name: ask.name, email: '', state: 'waiting', code: ask.code, at: new Date(ask.expires).toISOString() }]
      : [];
  }

  private decide(c: Conn, person: string, p: Record<string, unknown>) {
    const ask = this.active(person);
    if (!ask || ask.id !== p.ask || !ask.code) throw startAgain();
    if (typeof p.approve !== 'boolean') throw invalidParams('approve is true or false', 'approve');
    if (!p.approve) ask.finish({ state: 'refused' });
    else {
      try {
        if (!this.daemon.admin.approvers(person).length || this.recover(person, ask.node, ask.key) !== ask.recover) throw startAgain();
        if (!ask.recover && this.daemon.pairing.hasApprovedNode(ask.node)) throw startAgain();
      } catch (error) {
        ask.finish({ state: 'ended' });
        throw error;
      }
      const owner = person === OWNER;
      const role = c.role === 'owner' ? 'owner' : 'member';
      const params = { code: this.daemon.pairing.issueCode(), name: ask.name, node: ask.node, kind: 'mac' };
      const { token, device, node } = this.daemon.pairing.redeem(params, 'relay', {
        at: this.daemon.iso(),
        approval: { person, role, key: ask.key, recover: ask.recover },
      });
      const paired = this.daemon.admin.join(device);
      this.daemon.emit('devices', 'device.paired', { data: { ...paired } });
      const account = { server: 'https://account.example.test', device: device.id, owner, keys: [sampleMainKey.toString('base64url')] };
      const relay = owner ? { ...account, key: 'hld_fake_relay' } : account;
      ask.finish({ state: 'approved', grant: { accepted: true, token, device: device.id, node, relay } });
    }
    return { accepted: true };
  }

  private changed(person: string) {
    this.daemon.emit('device_asks', 'device.ask_changed', { agent: person });
  }
}
