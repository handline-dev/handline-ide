// One device in a menu that picks where work runs: its name, then small marks for what sets it apart.
import type { RunOn } from '@handline/app-data';
import { KeyRound, Users } from 'lucide-react';

export function DeviceChoice({ choice, here }: { choice: RunOn['shared'][number]; here: boolean }) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      <span className="truncate text-fg">{choice.title}</span>
      {choice.leastBusy && <span className="shrink-0 text-xs text-muted">{choice.leastBusy} now</span>}
      {choice.shared && (
        <span className="flex shrink-0 items-center gap-1 text-xs text-muted">
          <Users size={14} aria-hidden />
          Shared
        </span>
      )}
      {here && <span className="shrink-0 text-xs text-muted">this Mac</span>}
      {choice.loginMissing && <NotLoggedIn />}
    </span>
  );
}

export function NotLoggedIn() {
  return (
    <span className="flex shrink-0 items-center gap-1 text-xs text-warning-text">
      <KeyRound size={12} aria-hidden />
      Not logged in
    </span>
  );
}
