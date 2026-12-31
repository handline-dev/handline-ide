// One device in a menu that picks where work runs: its name, then small marks for what sets it apart.
import type { RunOn } from '@handline/app-data';
import { CloudOff, KeyRound, Users } from 'lucide-react';

/** An unavailable one says why nothing can go there: its name and marks dim, the reason does not. */
export function DeviceChoice({ choice, here }: { choice: RunOn['shared'][number]; here: boolean }) {
  const { unavailable } = choice;
  const dim = unavailable ? 'opacity-60' : '';
  return (
    <span className="flex min-w-0 items-center gap-2">
      <span className={`truncate ${unavailable ? 'text-muted opacity-60' : 'text-fg'}`}>{choice.title}</span>
      {choice.leastBusy && <span className="shrink-0 text-xs text-muted">{choice.leastBusy} now</span>}
      {choice.shared && (
        <span className={`flex shrink-0 items-center gap-1 text-xs text-muted ${dim}`}>
          <Users size={14} aria-hidden />
          Shared
        </span>
      )}
      {here && <span className={`shrink-0 text-xs text-muted ${dim}`}>this Mac</span>}
      {unavailable ? (
        <span className="flex shrink-0 items-center gap-1 text-xs text-muted">
          {choice.offline && <CloudOff size={12} aria-hidden />}
          {choice.loginMissing && <KeyRound size={12} aria-hidden />}
          {unavailable}
        </span>
      ) : (
        choice.loginMissing && <NotLoggedIn />
      )}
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
