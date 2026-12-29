// The offline door: while the main computer is away, a runner Mac's loopback relay door says `offline` in its hello and answers one call,
// chat.page, from that Mac's copy of the person's store. It is not a connection to the daemon: the client stays reconnecting, keeps this
// one beside it for that call, and lets it go once the daemon is reached.
import type { ChatMessage } from '#src/protocol.ts';
import { RpcError } from '#src/errors.ts';
import type { Transport } from '#src/transport.ts';

/** A transcript row as the store holds it: `body` is the JSON of its `kind` (text, thinking, tool_use, tool_result). */
export type OfflineRow = { id: number; seq: number; at: number; kind: string; body: string };
export type OfflineSay = { id: number; ts: number; from: ChatMessage['from']; to: ChatMessage['to']; body: string; state: string };

/** What chat.page answers from the copy: not the page's own shape. `matched_at` is when the copy last held all it was sent. */
export type OfflineChat = { matched_at: string; behind_s: number; says: OfflineSay[]; transcript: OfflineRow[] };

export class OfflineDoor {
  private nextId = 1;
  private waiting = new Map<number, { ok: (r: OfflineChat) => void; fail: (e: Error) => void }>();
  readonly transport: Transport;
  private closed: () => void;

  constructor(transport: Transport, closed: () => void) {
    this.transport = transport;
    this.closed = closed;
    transport.onmessage = (line) => this.receive(line);
    transport.onclose = () => this.end();
  }

  chat(agent: string): Promise<OfflineChat> {
    const id = this.nextId++;
    return new Promise((ok, fail) => {
      this.waiting.set(id, { ok, fail });
      this.transport.send(JSON.stringify({ jsonrpc: '2.0', id, method: 'chat.page', params: { agent } }));
    });
  }

  close(): void {
    this.transport.onclose = null;
    this.transport.close();
    this.end();
  }

  private end(): void {
    for (const w of this.waiting.values()) w.fail(new RpcError('transport', 'connection lost'));
    this.waiting.clear();
    this.closed();
  }

  private receive(line: string): void {
    let msg: { id?: number; result?: OfflineChat; error?: { message: string; data?: Record<string, unknown> } };
    try {
      msg = JSON.parse(line);
    } catch {
      return;
    }
    const call = this.waiting.get(msg.id ?? 0);
    if (!call) return;
    this.waiting.delete(msg.id!);
    if (msg.error) call.fail(new RpcError((msg.error.data?.code as RpcError['code']) ?? 'internal', msg.error.message, msg.error.data));
    else call.ok(msg.result!);
  }
}
