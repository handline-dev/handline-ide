// Trial: three ways to fold a run of steps, picked by localStorage `steps-variant` (count, group, turn); unset keeps every row.
import type { TranscriptItem } from '@handline/client';
import { Brain, ChevronRight, FilePen, FileText, Search, SquareTerminal, Wrench, type LucideIcon } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { count } from '#src/format/count.ts';
import { ago, useNow } from '#src/format/time.ts';

export type Variant = 'list' | 'count' | 'group' | 'turn';
export const variant = (): Variant => {
  const v = globalThis.localStorage?.getItem('steps-variant');
  return v === 'count' || v === 'group' || v === 'turn' ? v : 'list';
};

/** What folds: a tool call that is not an edit (its change stays in view), thinking, and the agent's own text, which is no message. */
export const folds = (i: TranscriptItem) => i.kind === 'thinking' || i.kind === 'reply' || (i.kind === 'tool' && !i.diff);

const KIND: Record<string, { icon: LucideIcon; did: (n: number) => string; doing: string }> = {
  Bash: { icon: SquareTerminal, did: (n) => `ran ${count(n, 'command')}`, doing: 'Running' },
  Read: { icon: FileText, did: (n) => `read ${count(n, 'file')}`, doing: 'Reading' },
  Grep: { icon: Search, did: (n) => `searched ${n === 1 ? 'once' : `${n} times`}`, doing: 'Searching' },
  Glob: { icon: Search, did: (n) => `searched ${n === 1 ? 'once' : `${n} times`}`, doing: 'Searching' },
  Edit: { icon: FilePen, did: (n) => `edited ${count(n, 'file')}`, doing: 'Editing' },
  thinking: { icon: Brain, did: () => 'thought', doing: 'Thinking' },
};
const kindOf = (i: TranscriptItem) => (i.kind === 'thinking' ? 'thinking' : (i.tool ?? 'tool'));

/** "Thought, read 2 files, ran 3 commands": each kind once, in the order it first came. */
export function summary(items: TranscriptItem[]): string {
  const n = new Map<string, number>();
  for (const i of items) if (i.kind !== 'reply') n.set(kindOf(i), (n.get(kindOf(i)) ?? 0) + 1);
  const s = [...n].map(([k, c]) => KIND[k]?.did(c) ?? `used ${k}${c > 1 ? ` ${c} times` : ''}`).join(', ');
  return s.charAt(0).toUpperCase() + s.slice(1);
}

/** One folded run: a line that opens to its rows. `count` is plain muted words; `group` has a kind icon and, while a call runs, the
 *  newest call in the present tense; `turn` says only how long the turn worked. */
export function StepGroup({ items, v, rows }: { items: TranscriptItem[]; v: Variant; rows: ReactNode }) {
  const [open, setOpen] = useState(false);
  const live = [...items].reverse().find((i) => i.running);
  const now = useNow(live ? 1000 : null);
  const first = items[0]!;
  const last = items.at(-1)!;
  const label =
    v === 'turn'
      ? `Worked for ${ago(first.at, live ? now : Date.parse(last.at)).replace(/ ago$/, '')} · ${count(items.filter((i) => i.kind !== 'reply').length, 'step')}`
      : v === 'group' && live
        ? `${KIND[kindOf(live)]?.doing ?? live.tool} ${live.text ?? ''}`
        : summary(items);
  return (
    <div className="flex min-w-0 flex-col">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex min-w-0 items-center gap-2 py-0.5 text-left text-muted enabled:hover:text-fg"
      >
        {v === 'group' && <KindIcon i={live ?? first} live={!!live} />}
        <span className={`min-w-0 truncate ${v === 'group' && live ? 'font-mono text-xs text-fg' : ''}`}>{label}</span>
        <ChevronRight size={14} className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`} />
      </button>
      {open && <div className="mt-1 mb-1.5 ml-1.5 flex min-w-0 flex-col gap-0.5 border-l border-border pl-3">{rows}</div>}
    </div>
  );
}

function KindIcon({ i, live }: { i: TranscriptItem; live: boolean }) {
  const props = { size: 14, className: `shrink-0 ${live ? 'text-warning' : ''}` };
  const k = KIND[kindOf(i)];
  return k ? <k.icon {...props} /> : <Wrench {...props} />;
}
