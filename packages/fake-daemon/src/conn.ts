// What the fake daemon's connections and options are made of: one connection's state, the options a test passes, and the constants the
// hello reply and the replay of a write read.
import { RPC_CODES, type Caller, type Role, type Topic } from '@handline/contract';
import type { Transport } from '@handline/client';
import type { Attach } from '#src/session.ts';
import { badRequest, type Failure } from '#src/errors.ts';

export const TERMINAL_CAPS = { terminal_format: ['text', 'bytes', 'styled'], terminal_hosts: { fake: ['text', 'bytes', 'styled'] } };
export const TEXT_CAPS = { terminal_format: ['text'], terminal_hosts: { fake: ['text'] } };

// Writes whose reply is never replayed: a retry runs again and is judged on its own (a token is handed out once; a login code is kept
// nowhere; an office is told per connection).
export const UNKEPT = new Set([
  'device.pair',
  'device.redeem',
  'device.redeem_failed',
  'person.join',
  'device.ask',
  'device.ask_reveal',
  'device.ask_decide',
  'account.login_code',
  'signin.start',
  'signin.out',
  'presence.office',
]);

export interface Conn {
  transport: Transport;
  role: Role;
  caller: Caller;
  helloed: boolean;
  client: string; // the client hello named; '' before hello
  topics: Set<Topic> | null;
  attached: Map<string, Attach>; // terminal id -> how this connection watches it
  network: boolean; // came in through the paired-device listener
  door: string; // the IP of the network door it came in on; '' for the local socket
  paired: boolean; // a local connection always; a network one once hello carried a known token
  doorsTold?: string; // on a phone's connection, the master_door notice last sent ('' before the first)
  approvalKey?: string; // the applicant's public key supplied by the fake relay fixture
  registration?: { id: string; person: string }; // identity verified by the fake relay, independent of hello
}

export const viewerOf = (c: Pick<Conn, 'caller' | 'role'>): string =>
  c.role === 'anonymous' || c.caller.kind === 'agent' ? '' : c.caller.key;

export type AcceptOptions = {
  role?: Role;
  name?: string;
  person?: string;
  network?: boolean;
  door?: string;
  approvalKey?: string;
  registration?: string;
};

export interface FakeDaemonOptions {
  retention?: number; // events kept for resume; older ones give `gap`
  now?: () => Date;
  accounts?: boolean; // serve the account methods (default); false is a daemon that does not yet
  admin?: boolean; // serve stats, outlook, settings, standing answers, repos and worktrees (default); false is a daemon that does not yet
  chat?: boolean; // serve the chat methods (default); false is a daemon that does not yet
  inbox?: boolean; // serve the inbox methods (default); false is a daemon that does not yet
  bytes?: boolean; // offer the bytes terminal format (default); false is a daemon that serves text only
  relayPages?: boolean; // initially serve agent pages over the relay; defaults to false
}

export type Body = { result?: unknown; error?: { code: number; message: string; data: Record<string, unknown> } };

type IncomingCall = { id: number | string; method: string; params: Record<string, unknown> };

/** Read the RPC envelope before the connection checks whether it can call the method. */
export function readCall(line: string): IncomingCall | { id: unknown; body: Body } {
  let request: Partial<IncomingCall>;
  try {
    request = JSON.parse(line);
  } catch {
    return { id: null, body: { error: { code: -32700, message: 'The request is not valid JSON.', data: { code: 'bad_request' } } } };
  }
  if (typeof request.method !== 'string' || request.id === undefined) {
    return { id: request.id ?? null, body: failBody(badRequest('A request needs an id and a method.')) };
  }
  return { id: request.id, method: request.method, params: request.params ?? {} };
}

/** A bad_request that faults a param is invalid params (-32602); one about the call itself (its request_id, a batch) stays -32600. */
const rpcCode = (e: Failure) =>
  e.rpc ?? (e.code === 'bad_request' && e.data.field && e.data.field !== 'request_id' ? -32602 : RPC_CODES[e.code]) ?? -32603;
/** The error body a failure answers with. */
export const failBody = (e: Failure): Body => ({ error: { code: rpcCode(e), message: e.message, data: e.data } });

/** A call that answers later, as the daemon's held changes do: the reply goes once `done` settles, a Failure as the error. */
export class Later {
  readonly done: Promise<unknown>;
  constructor(done: Promise<unknown>) {
    this.done = done;
  }
}
