import { folds, stepLine } from '@handline/app-core/chat';
import type { TranscriptItem } from '@handline/client';
import { DiffCount } from '#src/ui/DiffCount.tsx';
import { Disclosure } from '#src/ui/Disclosure.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { fileOf } from '#src/layout/kinds.tsx';
import { ChevronRight } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { agoOrDate, count } from '@handline/app-core/shared';
import { useNow } from '@handline/app-react';
import { Step } from '#src/chat/TurnRecord.tsx';
import { LiveLine, StepGroup } from '#src/chat/StepGroup.tsx';
import { StepAgent, StepBody, opens } from '#src/chat/StepBody.tsx';
import { ReadImageRow } from '#src/chat/ReadImage.tsx';
import { isPicturePath } from '#src/viewer/fileTarget.ts';

/** A Chat agent's turn, which has no terminal to look at: each step on its own line as it lands, and a click opens what it did. A
 *  subagent's steps sit under the call that started it. */
export function StepRows({
  agent,
  items,
  extra = NONE,
  live,
  arrived = false,
}: {
  agent: string;
  items: TranscriptItem[];
  extra?: Map<number, ReactNode[]>;
  live?: string;
  /** The turn came while the chat was on screen, not with the chat as it opened. */
  arrived?: boolean;
}) {
  const ids = new Set(items.map((i) => i.id));
  const under = new Map<number, TranscriptItem[]>();
  for (const i of items) if (i.parent != null && ids.has(i.parent)) under.set(i.parent, [...(under.get(i.parent) ?? []), i]);
  const top = items.filter((i) => i.parent == null || !ids.has(i.parent));
  return (
    <StepAgent value={agent}>
      <div className="mb-8 flex w-full max-w-150 min-w-0 flex-col gap-3 text-sm">
        <Folded items={top} under={under} extra={extra} live={live} arrived={arrived} />
      </div>
    </StepAgent>
  );
}

/** Each run of steps as one line, the way a coding agent's terminal groups them; text alone stays as it is. */
const NONE = new Map<number, ReactNode[]>();

function Folded({
  items,
  under,
  extra,
  live,
  arrived,
}: {
  items: TranscriptItem[];
  under: Map<number, TranscriptItem[]>;
  extra: Map<number, ReactNode[]>;
  live?: string;
  arrived: boolean;
}) {
  // The steps the chat opened with: their groups just show.
  const [opened] = useState(() => new Set(arrived ? [] : items.map((i) => i.id)));
  const parts: TranscriptItem[][] = [];
  for (const i of items) {
    const prev = parts.at(-1);
    if (folds(i) && prev && folds(prev[0])) prev.push(i);
    else parts.push([i]);
  }
  const last = parts.at(-1);
  const liveGroup = !!live && !!last && folds(last[0]) && !last.every((i) => i.kind === 'reply');
  return [
    ...parts.map((p) =>
      p.every((i) => i.kind === 'reply') ? null : (
        // Its first and last step, so the reader's line is found again as the group gains steps (useChatScroll).
        <div key={p[0].id} data-id={`step:${p[0].id}`} data-last-step={p.at(-1)!.id} className="flex min-w-0 flex-col gap-3 empty:hidden">
          {folds(p[0]) ? (
            <StepGroup
              items={p}
              rows={rowList(p, under, extra)}
              live={p === last ? live : undefined}
              arrived={!p.some((i) => opened.has(i.id))}
            />
          ) : (
            <Rows items={p} under={under} extra={extra} />
          )}
        </div>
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
  return rowList(items, under, extra);
}

/** Each row keyed by its step, so an open group can tell a row added from one already there. */
function rowList(items: TranscriptItem[], under: Map<number, TranscriptItem[]>, extra: Map<number, ReactNode[]>) {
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
  if (i.tool === 'Read' && i.text && !i.lines) return <ReadRow i={i} />;
  const thinking = i.kind === 'thinking';
  const has = opens(i) || kids.length > 0;
  const sub =
    kids.length > 0 ? (
      <div className="flex flex-col gap-0.5">
        <Rows items={kids} under={under} />
      </div>
    ) : null;
  const meta = i.running
    ? `running ${agoOrDate(i.at, now)}`
    : kids.length
      ? count(kids.filter((k) => k.kind !== 'reply').length, 'step')
      : '';
  return (
    <Disclosure
      disabled={!has}
      className="flex min-w-0 items-baseline gap-2 py-0.5 text-left text-muted enabled:hover:text-fg"
      summary={(open) => (
        <>
          {i.running && <span aria-hidden className="size-2 shrink-0 self-center rounded-full bg-warning" />}
          <span className="min-w-0 truncate">{i.description || (thinking ? 'Thought' : stepLine(i))}</span>
          <DiffCount added={i.added} deleted={i.removed} />
          {meta && <span className="shrink-0 tabular-nums">{meta}</span>}
          {has && <ChevronRight size={14} className={`shrink-0 self-center transition-transform ${open ? 'rotate-90' : ''}`} />}
        </>
      )}
    >
      <div className="mt-1 mb-1.5 flex min-w-0 flex-col gap-1.5">
        <StepBody i={i} kids={sub} />
      </div>
    </Disclosure>
  );
}

/** A file it read: a picture opens in place; any other file opens in a tab, by the app's one click scheme. */
function ReadRow({ i }: { i: TranscriptItem }) {
  if (isPicturePath(i.text!)) return <ReadImageRow label={i.description || stepLine(i)} path={i.text!} />;
  return <ReadFile i={i} />;
}

function ReadFile({ i }: { i: TranscriptItem }) {
  const open = useOpenable(fileOf(i.text!));
  return (
    <button type="button" {...open} className="flex min-w-0 items-baseline gap-2 py-0.5 text-left text-muted hover:text-fg">
      <span className="min-w-0 truncate">{i.description || stepLine(i)}</span>
      <ChevronRight size={14} className="shrink-0 self-center" />
    </button>
  );
}
