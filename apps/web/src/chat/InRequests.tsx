// The small mark on a waiting proposal that says it waits in Requests too, by the same icon and word the sidebar gives Requests.
import { Inbox } from 'lucide-react';

export function InRequests({ className = '' }: { className?: string }) {
  return (
    <span className={`flex shrink-0 items-center gap-1 text-xs text-muted ${className}`}>
      <Inbox size={12} />
      Requests
    </span>
  );
}
