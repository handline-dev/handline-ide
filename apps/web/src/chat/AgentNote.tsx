import { Ago } from '#src/ui/Ago.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { Refs } from '#src/ui/refs.tsx';
import { SCHEDULE_SENDER, scheduledText } from '@handline/app-core';
import type { ChatMessage } from '@handline/client';
import { motion } from 'framer-motion';
import { useRead } from '@handline/app-data';
import { ArrowLeft, ArrowRight, CalendarClock } from 'lucide-react';
import { useState } from 'react';
import { spring } from '#src/motion.ts';
import { Markdown } from '#src/ui/Markdown.tsx';
import { Who } from '#src/ui/Who.tsx';

/** A message this agent sent another agent: one quiet line, set apart from the conversation, with to whom and the start of it.
 * A click opens it in place, whole (its height from none to its own), and closes it again. A message the daemon typed at the agent
 * on a schedule is the same quiet line, under the word Scheduled; a temp's note to it, under the task the temp holds. */
export function AgentNote({ m }: { m: ChatMessage }) {
  const [open, setOpen] = useState(false);
  const keep = useKeepPlace(open);
  const scheduled = m.from === SCHEDULE_SENDER;
  // A temp has no name of its own: its note is marked by the task it works on.
  const seat = useRead('agents.list', {}).data?.agents.find((a) => a.key === m.from && a.hired_from);
  const body = scheduled ? scheduledText(m.body) : m.body;
  const first = body.replace(/\s+/g, ' ').trim();
  return (
    // Like a message line, its time shows on hover in the row under it, which keeps its height so nothing moves.
    <div className="group flex max-w-150 min-w-0 flex-col items-start">
      <div className="-mx-2 flex max-w-full min-w-0 flex-col text-xs text-muted">
        <button
          type="button"
          {...keep}
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="flex min-w-0 items-center gap-2 rounded-md px-2 py-1 text-left outline-none hover:bg-hover/30 hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
        >
          {scheduled ? (
            <CalendarClock size={12} className="shrink-0" />
          ) : seat ? (
            <ArrowLeft size={12} className="shrink-0" />
          ) : (
            <ArrowRight size={12} className="shrink-0" />
          )}
          <span className="shrink-0 font-medium">
            {scheduled ? 'Scheduled' : seat ? seat.task ? `T${seat.task.id}` : <Who k={m.from} /> : <Who k={m.to} />}
          </span>
          {!open && (
            <span className="min-w-0 truncate">
              <Refs text={first} />
            </span>
          )}
        </button>
        <motion.div
          initial={false}
          animate={open ? { height: 'auto', opacity: 1 } : { height: 0, opacity: 0 }}
          transition={spring}
          className="overflow-hidden"
        >
          <div className="px-2 pt-1 pb-2 text-sm text-fg">
            <Markdown text={body} />
          </div>
        </motion.div>
      </div>
      <time
        dateTime={m.at}
        className="h-5 text-xs leading-5 text-muted opacity-0 transition-opacity group-hover:opacity-100 group-focus-within:opacity-100"
      >
        <Ago at={m.at} />
      </time>
    </div>
  );
}
