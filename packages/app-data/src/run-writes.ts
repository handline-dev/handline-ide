// A command block's run as the press leaves it, until the daemon's own event says more: running once its window opened, stopped once closed.
import type { Proposal, TranscriptItem } from '@handline/client';
import { edit, type Ctx } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import type { Patch } from '#src/write-spec.ts';

type Run = NonNullable<TranscriptItem['runs']>[number];
type Row = { id: number; runs?: Run[] };
type Page = { messages?: Row[]; items?: Row[] };
type Rows = 'messages' | 'items';

const inPage = (p: Page, rows: Rows, f: (r: Row) => Row): Page => (p[rows] ? { ...p, [rows]: p[rows].map(f) } : p);

/** Edits every cached chat message (`messages`) or reply (`items`), in a paged chat or one task's own conversation. */
function editRows(c: Ctx, rows: Rows, f: (r: Row) => Row) {
  for (const method of rows === 'messages' ? (['chat.page'] as const) : (['chat.page', 'chat.transcript'] as const))
    edit<Page & { pages?: Page[] }>({
      qc: c.qc,
      key: qk.resource(c.d, method),
      fn: (x) => (x.pages ? { ...x, pages: x.pages.map((p) => inPage(p, rows, f)) } : inPage(x, rows, f)),
    });
}

export const runWrites: Record<string, Patch> = {
  'shell.open': {
    reconcile: (c, p, result) => {
      const { block } = p as { block?: string };
      const { terminal } = result as { terminal: string };
      if (!block) return;
      const id = Number(/\d+/.exec(block)?.[0]);
      editRows(c, block.startsWith('r') ? 'items' : 'messages', (r) => {
        // The daemon's event may have told of this run already, and even of its end.
        if (r.id !== id || r.runs?.some((x) => x.terminal === terminal)) return r;
        const others = (r.runs ?? []).filter((x) => x.block !== block);
        return { ...r, runs: [...others, { block, terminal, started_at: c.now, state: 'running' }] };
      });
    },
  },
  'shell.close': {
    reconcile: (c, p) => {
      const { terminal } = p as { terminal: string };
      const live = (x: Run) => x.terminal === terminal && x.state === 'running';
      for (const rows of ['messages', 'items'] as const)
        editRows(c, rows, (r) => (r.runs?.some(live) ? { ...r, runs: r.runs.map((x) => (live(x) ? { ...x, state: 'stopped' } : x)) } : r));
    },
  },
  'proposal.stop': {
    reconcile: (c, p) => {
      const { proposal } = p as { proposal: number };
      edit<{ proposals: Proposal[] }>({
        qc: c.qc,
        key: qk.hrs(c.d),
        fn: (l) => ({
          ...l,
          proposals: l.proposals.map((x) =>
            x.id === proposal && x.run?.state === 'running' ? { ...x, run: { ...x.run, state: 'stopped' as const } } : x,
          ),
        }),
      });
    },
  },
};
