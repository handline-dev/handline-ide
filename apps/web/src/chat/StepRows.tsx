import type { TranscriptItem } from '@handline/client';
import { Disclosure } from '#src/ui/Disclosure.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { fileOf } from '#src/layout/kinds.tsx';
import { ChevronRight } from 'lucide-react';
import type { ReactNode } from 'react';
import { count } from '#src/format/count.ts';
import { ago, useNow } from '#src/format/time.ts';
import { Step } from '#src/chat/TurnRecord.tsx';
import { LiveLine, StepGroup, folds, stepLine } from '#src/chat/StepGroup.tsx';

/** A Chat agent's turn, which has no terminal to look at: each step on its own line as it lands, and a click opens what it did. A
 *  subagent's steps sit under the call that started it. */
export function StepRows({ items, extra = NONE, live }: { items: TranscriptItem[]; extra?: Map<number, ReactNode[]>; live?: string }) {
  const ids = new Set(items.map((i) => i.id));
  const under = new Map<number, TranscriptItem[]>();
  for (const i of items) if (i.parent != null && ids.has(i.parent)) under.set(i.parent, [...(under.get(i.parent) ?? []), i]);
  const top = items.filter((i) => i.parent == null || !ids.has(i.parent));
  return (
    <div className="mb-8 flex w-full max-w-150 min-w-0 flex-col gap-3 text-sm">
      <Folded items={top} under={under} extra={extra} live={live} />
    </div>
  );
}

/** Each run of steps as one line, the way a coding agent's terminal groups them; text alone stays as it is. */
const NONE = new Map<number, ReactNode[]>();

function Folded({
  items,
  under,
  extra,
  live,
}: {
  items: TranscriptItem[];
  under: Map<number, TranscriptItem[]>;
  extra: Map<number, ReactNode[]>;
  live?: string;
}) {
  const parts: TranscriptItem[][] = [];
  for (const i of items) {
    const prev = parts.at(-1);
    if (folds(i) && prev && folds(prev[0]!)) prev.push(i);
    else parts.push([i]);
  }
  const last = parts.at(-1);
  const liveGroup = !!live && !!last && folds(last[0]!) && !last.every((i) => i.kind === 'reply');
  return [
    ...parts.map((p) =>
      p.every((i) => i.kind === 'reply') ? null : folds(p[0]!) ? (
        <StepGroup key={p[0]!.id} items={p} rows={<Rows items={p} under={under} extra={extra} />} live={p === last ? live : undefined} />
      ) : (
        <Rows key={p[0]!.id} items={p} under={under} extra={extra} />
      ),
    ),
    live && !liveGroup && <LiveLine key="live" words="Working" minutes={live} />,
  ];
}

function Rows({
  items,
  under,
  extra = NONE,
}: {
  items: TranscriptItem[];
  under: Map<number, TranscriptItem[]>;
  extra?: Map<number, ReactNode[]>;
}) {
  return items.flatMap((i) => [
    ...(extra.get(i.id) ?? []),
    i.kind === 'reply' ? <Said key={i.id} text={i.text} /> : <StepRow key={i.id} i={i} kids={under.get(i.id) ?? []} under={under} />,
  ]);
}

/** The agent's own text, which is no message: folded like a thought, "Note", and opened to read. */
function Said({ text }: { text?: string }) {
  if (!text?.trim()) return null;
  return (
    <Disclosure
      className="flex min-w-0 items-baseline gap-2 py-0.5 text-left text-muted hover:text-fg"
      summary={(open) => (
        <>
          <span className="shrink-0">Note</span>
          <ChevronRight size={14} className={`shrink-0 self-center transition-transform ${open ? 'rotate-90' : ''}`} />
        </>
      )}
    >
      <p className="mt-1 mb-1.5 whitespace-pre-wrap text-muted">{text.trim()}</p>
    </Disclosure>
  );
}

function StepRow({ i, kids, under }: { i: TranscriptItem; kids: TranscriptItem[]; under: Map<number, TranscriptItem[]> }) {
  const now = useNow(i.running ? 1000 : null);
  if (i.kind !== 'tool' && i.kind !== 'thinking') return <Step i={i} />;
  if (i.tool === 'Read' && i.text && !i.output) return <ReadRow i={i} />;
  const thinking = i.kind === 'thinking';
  const out = thinking ? '' : (i.output ?? '');
  const body: ReactNode =
    (thinking && i.text) || kids.length || i.diff || out ? (
      <>
        {thinking && <p className="text-muted italic">{i.text}</p>}
        {kids.length > 0 && (
          <div className="flex flex-col gap-0.5">
            <Rows items={kids} under={under} />
          </div>
        )}
        {i.diff ? <Diff d={i.diff} /> : out && <Output text={out} dropped={i.dropped_lines} />}
      </>
    ) : null;
  const meta = i.running ? `running ${ago(i.at, now)}` : kids.length ? count(kids.filter((k) => k.kind !== 'reply').length, 'step') : '';
  return (
    <Disclosure
      disabled={!body}
      className="flex min-w-0 items-baseline gap-2 py-0.5 text-left text-muted enabled:hover:text-fg"
      summary={(open) => (
        <>
          {i.running && <span aria-hidden className="size-2 shrink-0 self-center rounded-full bg-warning" />}
          {i.description ? (
            <span className="min-w-0 truncate">{i.description}</span>
          ) : (
            <>
              <span className="min-w-0 truncate">{thinking ? 'Thought' : stepLine(i)}</span>
            </>
          )}
          {i.diff && !!i.added && <span className="shrink-0 text-success tabular-nums">+{i.added}</span>}
          {i.diff && !!i.removed && <span className="shrink-0 text-danger tabular-nums">−{i.removed}</span>}
          {meta && <span className="shrink-0 tabular-nums">{meta}</span>}
          {body && <ChevronRight size={14} className={`shrink-0 self-center transition-transform ${open ? 'rotate-90' : ''}`} />}
        </>
      )}
    >
      <div className="mt-1 mb-1.5 flex min-w-0 flex-col gap-1.5">{body}</div>
    </Disclosure>
  );
}

const block = 'overflow-x-auto rounded-lg bg-surface px-2.5 py-2 font-mono text-xs whitespace-pre';

function Output({ text, dropped }: { text: string; dropped?: number }) {
  return (
    <div>
      <pre className={`${block} text-fg`}>{text}</pre>
      {!!dropped && <p className="mt-1 text-xs text-muted">{dropped} more lines not kept</p>}
    </div>
  );
}

/** An edit's change, line by line: added green, removed red, the rest as it was. */
function Diff({ d }: { d: NonNullable<TranscriptItem['diff']> }) {
  return (
    <div>
      <pre className={block}>
        {d.hunks.flatMap((h, n) => [
          ...(n > 0
            ? [
                <span key={`gap${n}`} className="block text-muted">
                  ⋯
                </span>,
              ]
            : []),
          ...h.lines.map((l, k) => (
            <span
              key={`${n}:${k}`}
              className={`block ${l.startsWith('+') ? 'text-success' : l.startsWith('-') ? 'text-danger' : 'text-muted'}`}
            >
              {l}
            </span>
          )),
        ])}
      </pre>
      {!!d.dropped_lines && <p className="mt-1 text-xs text-muted">{d.dropped_lines} more lines not kept</p>}
    </div>
  );
}

/** A file it read: the row opens that file in a tab, by the app's one click scheme. */
function ReadRow({ i }: { i: TranscriptItem }) {
  const open = useOpenable(fileOf(i.text!));
  return (
    <button type="button" {...open} className="flex min-w-0 items-baseline gap-2 py-0.5 text-left text-muted hover:text-fg">
      <span className="min-w-0 truncate">{i.description || stepLine(i)}</span>
      <ChevronRight size={14} className="shrink-0 self-center" />
    </button>
  );
}
