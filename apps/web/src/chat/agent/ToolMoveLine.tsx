import { useNameOf } from '@handline/app-data';
import type { TranscriptItem } from '@handline/client';
import { ArrowLeftRight } from 'lucide-react';
import { SessionLine } from '#src/chat/SessionLine.tsx';

/** Where the agent's new conversation started on another tool, and who moved it. */
export function ToolMoveLine({ at, moved }: { at: string; moved: NonNullable<TranscriptItem['tool_moved']> }) {
  const nameOf = useNameOf();
  const why = [`Moved to ${moved.to}`, moved.by && nameOf(moved.by)].filter(Boolean).join(' · ');
  return <SessionLine at={at} icon={<ArrowLeftRight size={12} />} why={why} />;
}
