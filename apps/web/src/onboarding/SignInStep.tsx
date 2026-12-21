// The first run's sign-in for an invited person: the Handline account in the browser, then the team opens. Opened by an invite page's
// Open Handline in an app already signed in, it asks Join <team> or Not now; it never joins by itself.
import { ArrowRight, ExternalLink, RotateCw } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { ShellApi } from '@handline/app-core/shared';
import { closeFirstRun, setTeam, useFirstRun } from '#src/onboarding/data/firstRun.ts';
import { StepHead, TownPicture } from '#src/onboarding/FirstRun.tsx';
import { shell } from '#src/shell.ts';
import { Button } from '#src/ui/Button.tsx';
import { toast } from '#src/ui/toast.tsx';

type Session = Awaited<ReturnType<NonNullable<ShellApi['accountSession']>>>;
type Failure = Extract<Session, { ok: false }>['code'];

/** What each refusal says, under the button; Try again stays the button. */
const FAILED: Record<Failure, string> = {
  cancelled: 'Sign-in cancelled',
  signin_failed: 'Sign-in did not finish',
  signed_out: 'Signed out',
  suspended: 'Account suspended',
  unavailable: 'Handline unreachable',
  no_team: 'No team on this account',
  approval_required: 'Waiting for approval',
  approval_refused: 'Approval refused',
  approval_expired: 'Approval expired',
  approval_ended: 'Approval ended',
  join_failed: 'The team did not open',
  bad_request: 'The team did not open',
};

export function SignInStep({ next }: { next: () => void }) {
  const run = useFirstRun();
  const name = run.team?.name ?? '';
  const [email, setEmail] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<Failure | null>(null);
  useEffect(() => {
    void shell()
      ?.accountSession?.()
      .then((r) => r.ok && setEmail(r.account?.email ?? null))
      .catch(() => {}); // unread, the button signs in first and the account answers then
  }, []);
  const open = async () => {
    const api = shell();
    if (!api?.accountSignIn || !api.accountOpenTeam) return;
    setBusy(true);
    setFailed(null);
    try {
      if (!email) {
        const s = await api.accountSignIn();
        if (!s.ok) return setFailed(s.code);
        setEmail(s.account?.email ?? null);
      }
      const t = await api.accountOpenTeam(run.team?.id);
      if (!t.ok) {
        // A lapsed session signs in again on Try again.
        if (t.code === 'signed_out' || t.code === 'suspended') setEmail(null);
        return setFailed(t.code);
      }
      // Offline, the shell opens it by itself once its main computer is back.
      if (t.status === 'offline') toast(`${name || 'Team'} offline`);
      setTeam({ id: t.id, name });
      next();
    } finally {
      setBusy(false);
    }
  };
  const joinOnly = run.byLink && !!email;
  const button = buttonOf({ failed: !!failed, email, joinOnly });
  const notNow = () => {
    setTeam(null);
    closeFirstRun();
  };
  const title = joinOnly ? `Join ${name || 'the team'}` : name ? `Sign in to open ${name}` : 'Sign in to your team';
  return (
    <div className="flex w-full max-w-md flex-col items-center gap-5">
      <TownPicture />
      <StepHead title={title} line={email ? `Signed in as ${email}` : 'Use the account you joined with'} />
      <div className="flex w-full max-w-xs flex-col items-center gap-2">
        <Button
          variant="primary"
          size="lg"
          className="w-full"
          busy={busy}
          icon={button.icon}
          iconEnd={!!email && !failed}
          onClick={() => void open()}
        >
          {button.label}
        </Button>
        {failed && <p className="text-center text-xs text-danger">{FAILED[failed]}</p>}
        {run.byLink && (
          <Button variant="ghost" onClick={notNow}>
            Not now
          </Button>
        )}
      </div>
    </div>
  );
}

/** The one button: Try again after a refusal, Join or Continue once signed in, else the browser sign-in. */
function buttonOf({ failed, email, joinOnly }: { failed: boolean; email: string | null; joinOnly: boolean }) {
  if (failed) return { label: 'Try again', icon: <RotateCw /> };
  if (email) return { label: joinOnly ? 'Join' : 'Continue', icon: <ArrowRight /> };
  return { label: 'Sign in with browser', icon: <ExternalLink /> };
}
