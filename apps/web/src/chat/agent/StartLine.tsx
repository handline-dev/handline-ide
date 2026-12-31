import { AlertCircle } from 'lucide-react';
import { clockTime } from '@handline/app-core/shared';
import { NoteLine } from '#src/chat/NoteLine.tsx';
import { useAgentBar } from '#src/chat/agent/AgentBar.tsx';

/** In the stream where it happened: a quiet record of the stop the daemon raised (a start that failed, a stall, a start-up dialog) with
 * the time and the daemon's raw reason behind Details. What gets it going is the bar over the message box, not this line. */
export function StartLine({ agent }: { agent: string }) {
  const { bar: shown } = useAgentBar(agent);
  // A move's bar may stand over the stop, whose record stays.
  const bar = shown?.over ?? shown;
  if (bar?.tone !== 'stop' || !bar.since) return null;
  return (
    <NoteLine
      quiet
      oneLine
      mark={<AlertCircle size={14} aria-label="Stopped" />}
      title={bar.subject}
      time={clockTime(bar.since)}
      details={bar.detail ? { title: bar.subject, raw: bar.detail } : null}
    />
  );
}
