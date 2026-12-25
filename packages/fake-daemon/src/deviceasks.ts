import { createHash, randomBytes } from 'node:crypto';
import type { DeviceAsk, DeviceApprovalGrant } from '@handline/contract';
import { Later, viewerOf, type Conn } from '#src/conn.ts';
import type { FakeDaemon } from '#src/daemon.ts';
import { badRequest, invalidParams, refused, settled } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';
import { EMAIL } from '#src/signin.ts';

const TTL = 600_000;
const LIMIT = 5;
const HISTORY_TTL = 24 * 60 * 60_000;
const HISTORY_LIMIT = 5;
const joiningMethods = new Set(['device.ask', 'device.ask_reveal', 'device.ask_wait']);
export const sampleMainKey = Buffer.alloc(32, 1);
const sampleNewKey = Buffer.alloc(32, 2);

const isJoiningAsk = (c: Conn, method: string) => c.network && !c.paired && c.door === 'relay' && joiningMethods.has(method);
const redeems = (method: string) => method === 'device.redeem' || method === 'device.redeem_failed';
export const mayCallBeforeHello = (c: Conn, method: string) => redeems(method) || method === 'person.join' || isJoiningAsk(c, method);
export const isDeviceAsk = (method: string) => joiningMethods.has(method) || method === 'device.asks' || method === 'device.ask_decide';
export function admitPairing(connection: Conn, method: string, knownToken: boolean): boolean {
  if (!connection.network || connection.paired) return true;
  return (
    redeems(method) ||
    (method === 'hello' && knownToken) ||
    (method === 'person.join' && connection.door === 'relay') ||
    isJoiningAsk(connection, method)
  );
}

type Outcome = { state: 'approved'; grant: DeviceApprovalGrant } | { state: 'refused' | 'expired' | 'ended' };
type Ask = {
  id: string;
  person: string;
  name: string;
  email: string;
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
type AskStart = Pick<Ask, 'person' | 'name' | 'email' | 'node' | 'key' | 'publicKey' | 'recover' | 'commitment'>;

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
  private settled = new Map<string, DeviceAsk[]>();
  private connections = new Map<Conn, Ask>();
  private starts = new Map<string, number[]>();

  constructor(daemon: FakeDaemon) {
    this.daemon = daemon;
    daemon.pairing.changed = () => daemon.emit('devices', 'device.pairing_changed', {});
  }

  seed(): void {
    const now = this.daemon.now().getTime();
    const row = { email: EMAIL };
    this.settled.set(OWNER, [
      { ...row, id: 'ask-approved', name: 'MacBook Air', state: 'approved', at: new Date(now - 15 * 60_000).toISOString() },
      { ...row, id: 'ask-refused', name: 'Mac mini', state: 'refused', at: new Date(now - 30 * 60_000).toISOString() },
      { ...row, id: 'ask-ended', name: 'Mac Studio', state: 'ended', at: new Date(now - 45 * 60_000).toISOString() },
    ]);
    const ask = this.openAsk(
      { ...row, person: OWNER, name: 'MacBook Pro', node: 'seed-mac', key: 'fixture:seed-mac', publicKey: sampleNewKey, commitment: '' },
      now,
    );
    ask.code = '038291';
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
    const email = this.daemon.people.accountOf(person)?.email ?? (person === OWNER ? EMAIL : 'member@example.com');
    const ask = this.openAsk({ person, name, email, node: p.node, key, publicKey, recover, commitment }, now);
    this.connections.set(c, ask);
    return { ask: ask.id, challenge: ask.challenge, expires_at: new Date(ask.expires).toISOString(), approvers };
  }

  private openAsk(start: AskStart, now: number): Ask {
    const { person } = start;
    const challenge = randomBytes(32).toString('base64url');
    const id = randomBytes(16).toString('hex');
    const expires = now + TTL;
    let resolveOutcome: (value: Outcome) => void = () => {};
    const outcome = new Promise<Outcome>((resolve) => (resolveOutcome = resolve));
    const timer = setTimeout(() => ask.finish({ state: 'expired' }), TTL).unref();
    const ask: Ask = {
      ...start,
      id,
      challenge,
      expires,
      waiting: false,
      result: outcome,
      finish: (value) => {
        if (this.open.get(person) !== ask) return;
        this.open.delete(person);
        clearTimeout(timer);
        resolveOutcome(value);
        if (ask.code) this.record(ask, value.state);
      },
    };
    this.open.set(person, ask);
    return ask;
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
    const recent = this.recent(person, this.daemon.now().getTime());
    if (!ask?.code) return recent;
    const { id, name, email, code } = ask;
    return [{ id, name, email, code, state: 'waiting', at: new Date(ask.expires).toISOString() }, ...recent];
  }

  private recent(person: string, now: number): DeviceAsk[] {
    const rows = (this.settled.get(person) ?? []).filter((row) => Date.parse(row.at) > now - HISTORY_TTL);
    if (rows.length) this.settled.set(person, rows);
    else this.settled.delete(person);
    return rows;
  }

  private record(ask: Ask, outcome: Outcome['state']): void {
    const { id, name, email, person, expires } = ask;
    const now = this.daemon.now().getTime();
    const state = outcome === 'expired' ? 'ended' : outcome;
    const at = new Date(outcome === 'expired' ? expires : state === 'ended' ? Math.min(now, expires) : now).toISOString();
    const recent = this.recent(person, now);
    const row = { id, name, email, state, at };
    this.settled.set(person, [row, ...recent].slice(0, HISTORY_LIMIT));
    this.changed(person);
  }

  /** An ask decided, ended or expired that the recent rows still hold is the settled refusal, saying how it ended; any other id is start again.
   *  Who settled it and from which device is not kept here: those read as none. */
  private settledRefusal(person: string, p: Record<string, unknown>) {
    const row = this.recent(person, this.daemon.now().getTime()).find((r) => r.id === p.ask);
    if (!row) return startAgain();
    if (typeof p.approve !== 'boolean') return invalidParams('approve is true or false', 'approve');
    return settled({
      outcome: row.state,
      same: row.state === (p.approve ? 'approved' : 'refused'),
      at: Math.floor(Date.parse(row.at) / 1000),
    });
  }

  private decide(c: Conn, person: string, p: Record<string, unknown>) {
    const ask = this.active(person);
    if (!ask || ask.id !== p.ask || !ask.code) throw this.settledRefusal(person, p);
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
