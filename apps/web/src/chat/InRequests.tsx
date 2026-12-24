// The small mark on a waiting proposal that says it waits in Requests too, by the same icon and word the sidebar gives Requests; it opens Requests.
import { Inbox } from 'lucide-react';
import { useOpenable } from '#src/layout/openable.tsx';

export function InRequests({ className = '' }: { className?: string }) {
  const open = useOpenable('requests');
  return (
    <button type="button" {...open} className={`flex shrink-0 items-center gap-1 text-xs text-muted hover:text-fg ${className}`}>
      <Inbox size={12} />
      Requests
    </button>
  );
}
