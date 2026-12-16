// A transport moves whole JSON-RPC messages as strings. Sockets frame them as lines; a WebSocket
// frames them as messages. The client and the fake daemon see only this interface.

export interface Transport {
  send(message: string): void;
  /** Sends message and settles once it is written out: resolves, or rejects when the write fails. */
  sent?(message: string): Promise<void>;
  close(): void;
  onmessage: ((message: string) => void) | null;
  onclose: (() => void) | null;
}

/** Sends m on t and settles once it is written; a transport without sent: once send returns. */
export const written = (t: Transport, m: string): void | Promise<void> => (t.sent ? t.sent(m) : t.send(m));

/** Splits a byte-stream's text into lines; a partial line waits for the rest. */
export class LineSplitter {
  private rest = '';
  push(chunk: string): string[] {
    const parts = (this.rest + chunk).split('\n');
    this.rest = parts.pop() ?? '';
    return parts.filter((p) => p.trim() !== '');
  }
}

/** Two linked in-memory ends; messages arrive on a later tick like a real socket. */
export function memoryPair(): [Transport, Transport] {
  const make = (): Transport & { peer?: Transport; closed: boolean } => ({
    closed: false,
    onmessage: null,
    onclose: null,
    send(m) {
      const p = this.peer;
      if (!this.closed && p)
        queueMicrotask(() => {
          if (!this.closed) p.onmessage?.(m);
        });
    },
    sent(m) {
      const p = this.peer;
      return new Promise((ok, fail) =>
        queueMicrotask(() => {
          if (this.closed || !p) return fail(new Error('closed'));
          p.onmessage?.(m);
          ok();
        }),
      );
    },
    close() {
      if (this.closed) return;
      this.closed = true;
      const p = this.peer as (Transport & { closed: boolean }) | undefined;
      queueMicrotask(() => {
        this.onclose?.();
        if (p && !p.closed) {
          p.closed = true;
          p.onclose?.();
        }
      });
    },
  });
  const a = make(),
    b = make();
  a.peer = b;
  b.peer = a;
  return [a, b];
}

/** Opens a connection; `signal` gives it up while it is still opening. */
export type Open = (url: string, signal?: AbortSignal) => Promise<Transport>;

/** Calls `onAbort` once `signal` is aborted, at once when it already is; the returned function stops listening. */
export function onGiveUp(signal: AbortSignal | undefined, onAbort: () => void): () => void {
  if (!signal) return () => {};
  if (signal.aborted) {
    onAbort();
    return () => {};
  }
  signal.addEventListener('abort', onAbort, { once: true });
  return () => signal.removeEventListener('abort', onAbort);
}

/** Browser, Electron renderer and React Native all have a global WebSocket. A browser opens one WebSocket at a time per address, so a
 * socket given up on while it opens is closed here: left opening, it would hold every later one to that address. */
export const webSocketTransport: Open = (url, signal) =>
  signal?.aborted
    ? Promise.reject(new Error(`gave up on ${url}`))
    : new Promise((resolve, reject) => {
        const ws = new WebSocket(url);
        const t: Transport = {
          onmessage: null,
          onclose: null,
          send: (m) => ws.send(m),
          close: () => ws.close(),
        };
        const off = onGiveUp(signal, () => {
          ws.close();
          reject(new Error(`gave up on ${url}`));
        });
        ws.onopen = () => {
          off();
          resolve(t);
        };
        ws.onmessage = (e) => t.onmessage?.(String(e.data));
        ws.onclose = () => t.onclose?.();
        ws.onerror = () => {
          off();
          reject(new Error(`cannot connect to ${url}`));
        };
      });

/** A reconnect: `from` is the last event seen before the connection was lost, if any. */
export interface Resumed {
  from: number | undefined;
  /** Whether the daemon was asked for what was missed after `from`: it replays it, or sends a gap. */
  replayed: boolean;
}
