import type { MethodName, Methods, Notifications, RequestId } from '#src/protocol.ts';
import type { Transport } from '#src/transport.ts';
import type { MasterSays } from '#src/master.ts';

/** A call's params; the client fills in request_id on writes. */
export type CallParams<M extends MethodName> = Omit<Methods[M]['params'], 'request_id'> & { request_id?: RequestId };

export type HelloResult = Methods['hello']['result'];

export type ConnectionState = 'connecting' | 'open' | 'reconnecting' | 'closed';

export interface ClientOptions {
  /** Opens a connection; `signal` is aborted when the try is given up on (its deadline, a wake, close), and a connection still opening then closes. */
  connect: (signal: AbortSignal) => Promise<Transport>;
  client: string; // who is calling; the daemon names this actor on what it does
  token?: string | (() => string | undefined); // the device token from pairing, or read at each hello; the network listener admits no one without it
  key?: () => string | null; // the founder key, read at each hello: the person's own app proves itself on the Unix socket with it
  founder?: boolean | (() => boolean); // read at each hello: a hello not answered as the founder (no key yet) drops the connection to be retried, not kept at a lower role
  reconnect?: { minMs: number; maxMs: number; tryMs?: number | (() => number) } | false; // tryMs: how long one try may take, read at each; TRY_MS when left out
  newRequestId?: () => string;
  /** Methods answered by something other than the daemon connection (the desktop shell, for calls this caller may not make itself); each throws what a failed call throws. */
  relay?: { [M in MethodName]?: (params: CallParams<M>) => Promise<Methods[M]['result']> };
  /** The highest master seen: a hello naming a lower one is refused (and `below` told), so the next connect is tried. */
  master?: { floor: () => MasterSays | null; below?: (said: MasterSays) => void };
}

/** A notice with its method in `kind`: one whose own params have a `kind` does not build, as that would overwrite the method. */
type KindFree = { [M in keyof Notifications]: 'kind' extends keyof Notifications[M] ? never : M }[keyof Notifications];
type Kinded<M extends KindFree> = { kind: M } & Notifications[M];

/** A doc notice, its method in `kind`. */
export type DocNotice = Kinded<'doc_changed'> | Kinded<'doc_closed'>;

/** A watched screen source's notice, its method in `kind`. */
export type ScreenNotice = Kinded<'screen_frame'> | Kinded<'screen_action'> | Kinded<'screen_holder'> | Kinded<'screen_ended'>;

/** A notice to the app that serves web tabs (webtab.serve), its method in `kind`. */
export type WebTabNotice =
  | Kinded<'webtab_open'>
  | Kinded<'webtab_go'>
  | Kinded<'webtab_close'>
  | Kinded<'webtab_user'>
  | Kinded<'webtab_look'>
  | Kinded<'webtab_watch'>
  | Kinded<'webtab_input'>
  | Kinded<'webtab_holder'>
  | Kinded<'webtab_page'>
  | Kinded<'webtab_dial'>;

export type Handler<T> = (value: T) => void;

/** A call sent and not yet answered. */
export interface Pending {
  id: number;
  method: string;
  params: unknown;
  resolve: (v: unknown) => void;
  reject: (e: Error) => void;
}
