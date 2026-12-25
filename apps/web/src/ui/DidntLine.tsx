// The red line under a name when its last try failed: "Didn't log in · the reason". One look for an account's login and the GitHub connection.
import { CircleAlert } from 'lucide-react';

export function DidntLine({ what, said }: { what: string; said: string }) {
  return (
    <span className="mt-0.5 flex min-w-0 items-center gap-1 text-xs text-danger">
      <CircleAlert size={12} className="shrink-0" />
      <span className="truncate">{`${what} · ${said}`}</span>
    </span>
  );
}
