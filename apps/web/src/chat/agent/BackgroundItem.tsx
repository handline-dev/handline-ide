import { useNow } from '@handline/app-react';
import { useRead, useWrite } from '@handline/app-data';
import type { AgentJob, AgentView } from '@handline/client';
import { Bot, CircleStop, Eye, Layers, Terminal } from 'lucide-react';
import { Spinner } from '#src/ui/Loading.tsx';
import { useState, type ReactNode } from 'react';
import { chip } from '#src/chat/agent/menuParts.tsx';
import { agoOrDate } from '@handline/app-core/shared';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { PopRow } from '#src/chat/agent/PopRow.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { CommandBox } from '#src/chat/agent/CommandBox.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { uuid } from '#src/ui/uuid.ts';

export type Job = NonNullable<AgentView['background']>[number];

const kindIcon: Record<Job['kind'], ReactNode> & Partial<Record<string, ReactNode>> = {
  shell: <Terminal size={13} aria-label="shell" />,
  monitor: <Eye size={13} aria-label="monitor" />,
  subagent: <Bot size={13} aria-label="subagent" />,
};

/** What runs behind an agent's prompt, oldest first: its kind, what it is, and how long it has run. */
export function JobList({ jobs }: { jobs: Job[] }) {
  const now = useNow();
  return (
    <ul className="max-h-64 max-w-80 overflow-y-auto">
      {jobs.map((j, i) => (
        <li key={i} title={j.label} className="flex h-6 items-center gap-2 px-2 text-xs">
          <span className="shrink-0 text-muted">{kindIcon[j.kind]}</span>
          <span className="min-w-0 flex-1 truncate text-fg">{j.label}</span>
          <span className="ml-4 shrink-0 text-muted tabular-nums">{agoOrDate(j.since, now)}</span>
        </li>
      ))}
    </ul>
  );
}

/** The chip's panel: each job with the last line it wrote, a click on one opening its last few, one at a time, and a shell's Stop; Stop
 *  all at the foot while it can act. Read when it opens. */
function JobPanel({ agent, fallback }: { agent: string; fallback: Job[] }) {
  const now = useNow();
  const data = useRead('agent.jobs', { agent }).data;
  const stopAll = useWrite('agent.jobs.stop', agent);
  const [open, setOpen] = useState<string | null>(null);
  const keep = useKeepPlace(open);
  // a shell that just ended can leave the chip a moment behind
  if (!data || data.jobs.every((j) => j.server != null))
    return (
      <div className="p-1">
        <JobList jobs={fallback} />
      </div>
    );
  const jobs = data.jobs.filter((j) => j.server == null);
  return (
    <>
      <ul className="max-h-80 divide-y divide-border overflow-y-auto">
        {jobs.map((j, i) => {
          const key = j.id || String(i);
          return (
            <JobRow
              key={key}
              agent={agent}
              job={j}
              now={now}
              open={open === key}
              onToggle={() => setOpen(open === key ? null : key)}
              keep={keep}
            />
          );
        })}
      </ul>
      {data.stop_all && (jobs.length > 1 || !stoppable(jobs[0])) && (
        <div className="flex justify-end border-t border-border px-2 py-1">
          <button
            type="button"
            disabled={stopAll.isPending}
            aria-busy={stopAll.isPending}
            onClick={() => stopAll.mutate({ agent, request_id: uuid() }, { onError: notStopped })}
            className="flex h-7 items-center gap-1.5 rounded-md px-1.5 text-sm text-fg outline-none hover:bg-hover focus-visible:ring-2 focus-visible:ring-accent disabled:text-muted"
          >
            {stopAll.isPending ? <Spinner size={14} /> : <CircleStop size={14} />}
            Stop all
          </button>
        </div>
      )}
    </>
  );
}

const stoppable = (job: AgentJob | undefined) => job?.stoppable === true && job.id !== '';

const notStopped = (e: unknown) => toastFailed('Not stopped', e);

function JobRow({
  agent,
  job,
  now,
  open,
  onToggle,
  keep,
}: {
  agent: string;
  job: AgentJob;
  now: number;
  open: boolean;
  onToggle: () => void;
  keep: ReturnType<typeof useKeepPlace>;
}) {
  const stop = useWrite('agent.job.stop', agent);
  const lines = (job.output ?? []).filter((l) => l.trim());
  return (
    <PopRow
      icon={kindIcon[job.type] ?? <Layers size={13} aria-label={job.type} />}
      name={job.name}
      since={job.started != null ? agoOrDate(new Date(job.started * 1000).toISOString(), now) : null}
      open={open}
      onToggle={onToggle}
      keep={keep}
      actions={
        stoppable(job) && (
          <IconButton
            label="Stop"
            busy={stop.isPending}
            className="text-fg!"
            onClick={() => stop.mutate({ agent, job: job.id, request_id: uuid() }, { onError: notStopped })}
          >
            <CircleStop size={14} />
          </IconButton>
        )
      }
    >
      <CommandBox command={job.command ?? job.name} lines={lines} />
    </PopRow>
  );
}

/** On the line under the message box: how many jobs run; a click opens them with their output and Stop. Nothing while none run. */
export function BackgroundItem({ agent, jobs: all }: { agent: string; jobs: Job[] }) {
  // a shell that runs a server shows and stops in the servers chip
  const jobs = all.filter((j) => j.server == null);
  if (jobs.length === 0) return null;
  return (
    <Popover
      side="top"
      align="start"
      trigger={
        <button type="button" className={`${chip} shrink-0`}>
          <Layers size={13} className="shrink-0" />
          <span>
            {jobs.length}
            <span className="sr-only @2xl:not-sr-only"> running</span>
          </span>
        </button>
      }
    >
      <div className="-m-3 w-md">
        <JobPanel agent={agent} fallback={jobs} />
      </div>
    </Popover>
  );
}
