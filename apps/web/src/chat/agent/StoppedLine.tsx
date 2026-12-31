import { AlertCircle } from 'lucide-react';
import { clockTime } from '@handline/app-core/shared';
import type { TranscriptItem } from '@handline/client';
import { NoteLine } from '#src/chat/NoteLine.tsx';

/** In the stream, after the agent works again: a quiet record of a stop that asked for a person, when it began and when it ended. */
export function StoppedLine({ stopped }: { stopped: NonNullable<TranscriptItem['stopped']> }) {
  const subject = `${stopped.title} at ${clockTime(stopped.since)}`;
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
