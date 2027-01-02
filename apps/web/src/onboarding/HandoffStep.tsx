// The first run opened by the invite page's Open Handline: who the link's one-time code would sign in and for which team, to confirm,
// or that the link expired. Without a code the app holds, the step is the usual sign-in (`fallback`).
import { ArrowRight, Clock, RotateCw } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import type { ShellApi } from '@handline/app-core/shared';
import { closeFirstRun, hideBack, openTeamLink, setTeam } from '#src/onboarding/data/firstRun.ts';
import { StepHead, TownPicture } from '#src/onboarding/FirstRun.tsx';
import { GitHubMark, GoogleMark } from '#src/settings/SignInButtons.tsx';
import { shell } from '#src/shell.ts';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

type Look = Awaited<ReturnType<NonNullable<ShellApi['accountHandoffLook']>>>;
const ROLE: Record<string, string> = { owner: 'Owner', member: 'Member' };
const refusalLine = (code?: string) => (code === 'signing_out' ? 'Last sign-out not finished' : 'The team did not open');

export function HandoffStep({ team, next, fallback }: { team: { id: string; name: string }; next: () => void; fallback: ReactNode }) {
  const [look, setLook] = useState<Look | null>(null);
  const [expired, setExpired] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  const [away, setAway] = useState(false);
  useEffect(() => {
    void shell()
      ?.accountHandoffLook?.(team.id)
      .then(setLook)
      .catch(() => setAway(true)); // unread, the usual sign-in takes over
  }, [team.id]);
  const shown = !away && (look === null || look.ok || look.code === 'expired');
  useEffect(() => {
    hideBack(shown);
    return () => hideBack(false);
  }, [shown]);
  const opened = (t: Awaited<ReturnType<NonNullable<ShellApi['accountOpenTeam']>>>) => {
    if (!t.ok) {
      if (t.code === 'expired') return setExpired(true);
      return setFailed(refusalLine(t.code));
    }
    if (t.status === 'approval') return openTeamLink({ id: t.id, name: team.name }, { approval: t });
    setTeam({ id: t.id, name: team.name });
    next();
  };
  const join = () => {
    setFailed(null);
    void shell()?.accountHandoffJoin?.(team.id).then(opened);
  };
  // A browser sign-in, then the team opens with that account.
  const signInAgain = async () => {
    setFailed(null);
    const api = shell();
    const s = await api?.accountSignIn?.();
    if (!s?.ok) return setFailed(refusalLine(s?.code));
    opened((await api?.accountOpenTeam?.(team.id)) ?? { ok: false, code: 'bad_request' });
  };
  const notNow = () => {
    setTeam(null);
    closeFirstRun();
  };
  if (away || (look && !look.ok && look.code !== 'expired')) return <>{fallback}</>;
  if (look === null) return <Spinner size={16} />;
  const failureLine = failed && <p className="text-center text-xs text-danger">{failed}</p>;
  if (expired || !look.ok)
    return (
      <div className="flex w-full max-w-md flex-col items-center gap-5">
        <span className="flex size-10 items-center justify-center rounded-full bg-surface text-muted">
          <Clock size={20} />
        </span>
        <StepHead title="This link expired" line={`Connect again to finish joining ${team.name}`} />
        <div className="flex w-full max-w-xs flex-col items-center gap-2">
          <Button variant="primary" size="lg" className="w-full" icon={<RotateCw />} onClick={() => void signInAgain()}>
            Connect again
          </Button>
          {failureLine}
          <Button variant="ghost" onClick={notNow}>
            Not now
          </Button>
        </div>
      </div>
    );
  return (
    <div className="flex w-full max-w-md flex-col items-center gap-5">
      <TownPicture />
      <StepHead title={`Join ${team.name}?`} line={`As ${ROLE[look.role] ?? look.role}`} />
      <div className="flex w-full max-w-xs items-center gap-2 rounded-md border border-border px-3 py-2 text-sm">
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-surface text-xs font-medium">
          {look.email.slice(0, 1).toUpperCase()}
        </span>
        <span className="min-w-0 flex-1 truncate">{look.email}</span>
        {look.provider && (
          <span className="inline-flex size-3.5 shrink-0" title={look.provider === 'github' ? 'GitHub' : 'Google'}>
            {look.provider === 'github' ? <GitHubMark /> : <GoogleMark />}
          </span>
        )}
      </div>
      <div className="flex w-full max-w-xs flex-col items-center gap-2">
        <Button variant="primary" size="lg" className="w-full" icon={<ArrowRight />} iconEnd onClick={join}>
          {`Join ${team.name}`}
        </Button>
        {failureLine}
        <Button variant="ghost" onClick={() => void signInAgain()}>
          Not you? Use another account
        </Button>
      </div>
    </div>
  );
}
