// A text terminal view's daemon calls, kept out of the client: its snapshot in colour when offered, its older scrollback, and a retry.
import type { Row, TerminalSnapshot } from '#src/protocol.ts';
import type { TerminalView } from '#src/terminal-view.ts';

type Format = 'text' | 'styled';

/** Colour when the daemon offers it; a host that cannot serve it refuses as `unsupported` and plain text is asked for. */
export async function snapshotOf(ask: (f: Format) => Promise<unknown>, styled: boolean): Promise<TerminalSnapshot> {
  const snap = styled
    ? await ask('styled').catch((e: { gate?: string }) => {
        if (e.gate !== 'unsupported') throw e;
        return ask('text');
      })
    : await ask('text');
  return snap as TerminalSnapshot;
}

/** Puts a terminal.history reply above what the view holds. */
export function prependRows(v: TerminalView, h: { first: number; lines: unknown; more: boolean }): void {
  const rows = h.lines as Row[];
  v.prependHistory({ first: h.first, lines: rows.map((r) => r.text), more: h.more, spans: rows.map((r) => r.spans) });
}

/** Runs `attach` after `delay`, doubling up to 10 s on each failure, while `live` says the view is still wanted. */
export function attachLater(attach: () => Promise<void>, live: () => boolean, delay: number): void {
  setTimeout(() => {
    if (!live()) return;
    void attach().catch(() => attachLater(attach, live, Math.min(delay * 2, 10_000)));
  }, delay);
}
