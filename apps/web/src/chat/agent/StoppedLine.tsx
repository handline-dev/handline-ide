import { AlertCircle } from 'lucide-react';
import { clockTime } from '@handline/app-core/shared';
import { useAgents } from '@handline/app-data';
import type { TranscriptItem } from '@handline/client';
import { NoteLine } from '#src/chat/NoteLine.tsx';

/** In the stream, after the agent works again: a quiet record of a stop that asked for a person, when it began and when it ended. */
export function StoppedLine({ agent, stopped }: { agent: string; stopped: NonNullable<TranscriptItem['stopped']> }) {
  const name = useAgents().data?.agents.find((a) => a.key === agent)?.name ?? agent;
  const subject = `${name} ${stopped.title.charAt(0).toLowerCase()}${stopped.title.slice(1)} at ${clockTime(stopped.since)}`;
  return (
    <NoteLine
      quiet
      oneLine
      mark={<AlertCircle size={14} aria-label="Stopped" />}
      title={subject}
      time={`working again at ${clockTime(stopped.ended_at)}`}
      details={stopped.detail ? { title: subject, raw: stopped.detail } : null}
    />
  );
}
