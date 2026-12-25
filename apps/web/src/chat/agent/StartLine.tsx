import { AlertCircle, KeyRound } from 'lucide-react';
import { useAgents, useNameOf } from '@handline/app-data';
import { activityOf, clockTime } from '@handline/app-core/shared';
import { NoteLine } from '#src/chat/NoteLine.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { openSettings } from '#src/settings/open.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { Button } from '#src/ui/Button.tsx';
import { useNeedsLogin } from '#src/chat/agent/HoldBar.tsx';
import { SetGoingButton, useSetGoing } from '#src/chat/agent/SetGoing.tsx';

/** The daemon's reason in a line: one sentence, no closing full stop. */
const plain = (text: string) => text.trim().replace(/\.$/, '');

/** A start trying again: the daemon's own words (which try, and why the last failed). */
export function useRetryLine(agent: string): string | null {
  const a = useAgents().data?.agents.find((x) => x.key === agent);
  return a?.status?.reason === 'retry' ? plain(a.status.text) : null;
}

/** In the stream where it happened: the retry under way, or the stop the daemon raised (a start that failed, a start-up dialog, a login
 * to make), with the one button that helps and the raw reason behind Details. The stop's place among the lines is its `since`. */
export function StartLine({ agent }: { agent: string }) {
  const a = useAgents().data?.agents.find((x) => x.key === agent);
  const terminal = useOpenable('shell');
  const going = useSetGoing(agent);
  const nameOf = useNameOf();
  const retry = useRetryLine(agent);
  const login = useNeedsLogin(a, a ? activityOf(a) : null);
  if (!a) return null;
  if (retry) return <NoteLine mark={<Spinner size={14} />} title="Starting again" words={retry.replace(/^Starting again\s*·\s*/i, '')} />;
  const need = a.needs_you?.source === 'daemon' && a.needs_you.kind !== 'switch_offer' ? a.needs_you : null;
  const act = activityOf(a);
  if (!need && going?.go === 'login' && login)
    return (
      <NoteLine
        mark={<AlertCircle size={14} className="text-danger" aria-label="Stopped" />}
        title="Login expired"
        action={<SetGoingButton agent={agent} going={going} terminal={terminal} />}
      />
    );
  if (!need || !act) return null;
  const failed = need.kind === 'start_failed' || need.kind === 'no_session';
  const full = a.status?.reason === 'wall' || a.status?.reason === 'full';
  const button = (primary: boolean) =>
    going && going.go !== 'switch' && going.go !== 'wake' ? (
      <SetGoingButton agent={agent} going={going} terminal={terminal} primary={primary} />
    ) : full ? (
      <Button
        {...(primary ? { variant: 'primary' as const } : {})}
        icon={<KeyRound size={14} />}
        onClick={() => openSettings({ section: 'accounts' })}
      >
        Accounts
      </Button>
    ) : null;
  const reason = need.text ? plain(need.text).replace(/^could(?: not|n't) start:\s*/i, '') : '';
  const words = reason ? reason[0].toUpperCase() + reason.slice(1) : undefined;
  return (
    <NoteLine
      mark={<AlertCircle size={14} className="text-danger" aria-label="Stopped" />}
      title={failed ? "Didn't start" : need.title}
      words={words}
      action={button(false)}
      time={clockTime(need.since)}
      details={
        need.detail ? { title: failed ? `Why ${nameOf(agent)} didn't start` : need.title, raw: need.detail, action: button(true) } : null
      }
    />
  );
}
