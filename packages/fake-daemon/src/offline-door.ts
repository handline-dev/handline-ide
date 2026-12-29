// The fake's offline door, as a runner Mac answers while the main computer is away (the Go daemon's runner/offlinedoor.go): hello says
// `offline`, chat.page answers from the person's copy in its own shape or refuses `store offline`, and everything else is refused.
import { PROTOCOL, type TranscriptItem } from '@handline/contract';
import type { Transport } from '@handline/client';
import type { FakeChat } from '#src/chat.ts';
import { refused, type Failure } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';

const seconds = (at: string) => Math.floor(Date.parse(at) / 1000);

/** An item as the rows of a store's transcript hold it; none for the kinds a transcript does not keep. */
function rowsOf(i: TranscriptItem): { id: number; seq: number; at: number; kind: string; body: string }[] {
  const seq = (i.id % 100_000) / (i.kind === 'reply' ? 2 : 1);
  const row = (kind: string, body: object) => ({ id: i.id, seq, at: seconds(i.at), kind, body: JSON.stringify(body) });
  if (i.kind === 'reply') return [row('text', { text: i.text })];
  if (i.kind === 'thinking') return [row('thinking', { text: i.text ?? '' })];
  if (i.kind !== 'tool') return [];
  const use = { id: `use-${i.id}`, tool: i.tool, input: { command: i.text, description: i.description } };
  return [row('tool_use', { tool_use: use }), row('tool_result', { tool_result: { tool_use_id: use.id, ok: !i.failed } })];
}

export class OfflineDoor {
  /** Whether this Mac may answer a chat from a copy, and when that copy last matched; null while the main computer is there. */
  private away: { copy: boolean; matchedAt: string } | null = null;
  private served = new Set<Transport>();
  private daemon: { chat: () => FakeChat; now: () => Date; drop: () => void };

  constructor(daemon: { chat: () => FakeChat; now: () => Date; drop: () => void }) {
    this.daemon = daemon;
  }

  /** Test control: the main computer goes away. Every connection drops and each new one meets this door, which answers chat.page from a
   * copy that last matched `matchedAt` (12 minutes ago by default), or, with `copy` false, refuses it `store offline`. */
  mainAway({ copy = true, matchedAt }: { copy?: boolean; matchedAt?: string } = {}): void {
    this.away = { copy, matchedAt: matchedAt ?? new Date(this.daemon.now().getTime() - 12 * 60_000).toISOString() };
    this.daemon.drop();
  }

  /** The main computer is back: this door's connections close, and the next ones reach the daemon. */
  mainBack(): void {
    this.away = null;
    this.cut();
  }

  /** Closes this door's connections. */
  cut(): void {
    for (const t of [...this.served]) t.close();
  }

  /** Takes a new connection while the main computer is away; false when it is there. */
  accept(transport: Transport): boolean {
    if (!this.away) return false;
    this.served.add(transport);
    transport.onclose = () => void this.served.delete(transport);
    transport.onmessage = (line) => {
      const { id, method, params } = JSON.parse(line) as { id: number; method: string; params: Record<string, unknown> };
      let body: object;
      try {
        body = { result: this.answer(method, params) };
      } catch (e) {
        const { code, message, data } = e as Failure;
        body = { error: { message, data: { ...data, code } } };
      }
      transport.send(JSON.stringify({ jsonrpc: '2.0', id, ...body }));
    };
    return true;
  }

  private answer(method: string, params: Record<string, unknown>): unknown {
    const away = this.away!;
    if (method === 'hello')
      return {
        protocol: PROTOCOL,
        min_client: 1,
        daemon: 'fake0000',
        transport: 'offline',
        role: 'member',
        caller: { kind: 'person', key: OWNER },
        capabilities: {},
        methods: ['chat.page'],
        offline: true,
      };
    if (method !== 'chat.page') throw refused({ gate: 'master', reason: 'main computer offline' });
    if (!away.copy) throw refused({ gate: 'store', reason: 'store offline' });
    const { messages, items } = this.daemon.chat().page(params, OWNER, () => []);
    return {
      matched_at: away.matchedAt,
      behind_s: seconds(this.daemon.now().toISOString()) - seconds(away.matchedAt),
      says: messages
        .filter((m) => m.kind !== 'task' && (m.from === OWNER || m.to === OWNER))
        .map((m) => ({ id: m.id, ts: seconds(m.at), from: m.from, to: m.to, body: m.body, state: m.state })),
      transcript: items.flatMap(rowsOf),
    };
  }
}
