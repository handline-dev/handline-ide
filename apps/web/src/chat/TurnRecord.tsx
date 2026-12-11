import { count } from '#src/format/count.ts';
import { Disclosure, STUCK, useKeepPlace } from '#src/ui/Disclosure.tsx';
import { StepAgent, StepBody, opens } from '#src/chat/StepBody.tsx';
import type { TurnRecord as Turn } from '@handline/app-core/shared';
import type { TranscriptItem } from '@handline/client';
import { askedOf } from '@handline/app-core/chat';
import { toolVerb } from '#src/chat/tool-words.ts';
import { RunRows } from '#src/chat/RunRows.tsx';
import { commandGist } from '@handline/app-core/shared';
import { motion } from 'framer-motion';
import { ChevronRight } from 'lucide-react';
import { useState } from 'react';
import { clock } from '#src/format/time.ts';
import { Ago } from '#src/ui/Ago.tsx';
import { fade as fadeIn } from '#src/motion.ts';
import { Markdown } from '#src/ui/Markdown.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { LiveLine, running, stepLine } from '#src/chat/StepGroup.tsx';

/** A turn's tool calls and the agent's own text, folded into one muted line ("Read docs/plan.md ›", "Ran 3 steps ›"), as Claude Code
 *  folds them: no card; a click opens them in order under it. */
export function TurnRecord({ agent, r: all, fade, live }: { agent: string; r: Turn; fade: boolean; live?: string }) {
  const [open, setOpen] = useState(false);
  const keep = useKeepPlace(open);
  // A permission ask still open is the prompt card at the chat's foot; it joins the record once answered.
  const items = all.items.filter((i) => !(i.kind === 'prompt' && i.open));
  const r = { ...all, items };
  const notes = items.filter((i) => i.kind === 'reply').length;
  const steps = items.length - notes; // a permission ask is a step as a tool call is
  const only = steps === 1 ? items.find((i) => i.kind !== 'reply') : undefined;
  if (!items.length) return live ? <LiveLine words="Working" minutes={live} /> : null;
  const what = only ? oneLine(only) : steps ? `Ran ${count(steps, 'step')}` : count(notes, 'note');
  return (
    <motion.div
      data-id={`record:${r.id}`}
      initial={fade ? { opacity: 0 } : false}
      animate={{ opacity: 1 }}
      transition={fadeIn}
      className="group flex flex-col items-start pb-3"
    >
      <div className="w-full max-w-150 text-sm">
        <button
          type="button"
          {...keep}
          aria-expanded={open}
          data-stick={open ? '' : undefined}
          onClick={() => setOpen(!open)}
          className={`flex max-w-full items-center gap-1 py-0.5 text-left text-muted hover:text-fg ${open ? `w-full ${STUCK}` : ''}`}
        >
          {live && <Spinner />}
          <span className="min-w-0 truncate">{live ? running(what) : what}</span>
          {live && <span className="shrink-0 tabular-nums">· {live}</span>}
          <ChevronRight size={14} className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`} />
          <time
            dateTime={r.until}
            title={clock(r.at) === clock(r.until) ? clock(r.at) : `${clock(r.at)} ~ ${clock(r.until)}`}
            className="ml-1 shrink-0 text-xs text-muted opacity-0 transition-opacity group-hover:opacity-100 group-focus-within:opacity-100"
          >
            <Ago at={r.until} />
          </time>
        </button>
        {open && (
          <StepAgent value={agent}>
            <div className="mt-1 ml-1 flex flex-col gap-1.5 border-l border-border pl-3">
              {r.items.map((i) => (
                <Step key={i.id} i={i} />
              ))}
            </div>
          </StepAgent>
        )}
      </div>
    </motion.div>
  );
}

/** One step as the folded line says it: the tool and what it touched, a permission ask as what it asked. */
function oneLine(i: TranscriptItem): string {
  if (i.kind === 'prompt') return `Asked to ${toolVerb(i.prompt?.tool)}${i.prompt?.command ? `: ${i.prompt.command}` : ''}`;
  if (askedOf(i)) return stepLine(i);
  if (i.kind === 'thinking') return 'Thought';
  return [i.tool, i.text].filter(Boolean).join(' ');
}

/** A tool call: its tool, then what it ran in mono, wrapped, never cut mid-path. A permission ask: who it waits on or how it ended, and
 *  the command, with what it does in plain words when its first word says so. The agent's text as it wrote it. */
export function Step({ i }: { i: TranscriptItem }) {
  if (i.kind === 'reply') return <div className="min-w-0 text-sm text-muted">{i.text && <Markdown text={i.text} />}</div>;
  if (i.kind === 'prompt') {
    const command = i.prompt?.command ?? null;
    const gist = commandGist(command);
    const a = i.answer;
    const answered = a && `${a.label}${a.by ? ` by ${a.by}` : ''}`;
    const ended = i.open ? 'your turn' : answered;
    return (
      <div className="flex min-w-0 flex-col gap-1">
        <p className="text-xs text-muted">
          <span className={i.open ? 'text-warning' : 'text-fg'}>Asked to {toolVerb(i.prompt?.tool)}</span>
          {gist && ` · ${gist}`}
          {ended && ` · ${ended}`}
        </p>
        {command && <Code text={command} />}
      </div>
    );
  }
  if (i.kind === 'thinking') return <Thought i={i} />;
  const asked = askedOf(i);
  const line = (
    <div className="flex min-w-0 items-baseline gap-2">
      {i.tool && <span className="shrink-0 text-xs text-muted">{i.tool}</span>}
      {i.text && <Code text={i.text} />}
      {asked && (
        <span title={asked.title} className="shrink-0 text-xs text-muted">
          {asked.word}
        </span>
      )}
    </div>
  );
  if (!asked?.output) return line;
  return (
    <div className="flex min-w-0 flex-col gap-1">
      {line}
      <RunRows rows={asked.output} command={i.text ?? ''} className="rounded-md border border-border" />
    </div>
  );
}

/** A thought, read whole (chat.step) once opened: the transcript carries only its line count. */
function Thought({ i }: { i: TranscriptItem }) {
  return (
    <Disclosure
      disabled={!opens(i)}
      className="flex min-w-0 items-baseline gap-2 text-left text-xs text-muted enabled:hover:text-fg"
      summary={(open) => (
        <>
          <span className="shrink-0">Thought</span>
          {opens(i) && <ChevronRight size={14} className={`shrink-0 self-center transition-transform ${open ? 'rotate-90' : ''}`} />}
        </>
      )}
    >
      <div className="mt-1 flex min-w-0 flex-col gap-1.5 text-sm">
        <StepBody i={i} kids={null} />
      </div>
    </Disclosure>
  );
}

/** What a step ran, in mono: whole and wrapped at three lines, the rest on hover. */
function Code({ text }: { text: string }) {
  return (
    <code title={text} className="line-clamp-3 min-w-0 font-mono text-xs break-all whitespace-pre-wrap text-fg">
      {text}
    </code>
  );
}
