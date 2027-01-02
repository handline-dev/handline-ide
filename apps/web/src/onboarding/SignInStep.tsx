// The first run's sign-in for an invited person: the Handline account in the browser, then the team opens. Opened by an invite page's
// Open Handline in an app already signed in, it asks Join <team> or Not now; it never joins by itself.
import { ArrowRight, ExternalLink, Laptop, Link2, RotateCw, X } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import type { ShellApi } from '@handline/app-core/shared';
import { closeFirstRun, hideBack, setTeam, takeApproval, useApprovalPath, useFirstRun } from '#src/onboarding/data/firstRun.ts';
import { StepHead, TownPicture } from '#src/onboarding/FirstRun.tsx';
import { HandoffStep } from '#src/onboarding/HandoffStep.tsx';
import { joinWithLink } from '#src/connection/join.tsx';
import { shell } from '#src/shell.ts';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toast } from '#src/ui/toast.tsx';

type Session = Awaited<ReturnType<NonNullable<ShellApi['accountSession']>>>;
type Failure = Extract<Session, { ok: false }>['code'];
type Approval = { code: string; approvers: { name: string; kind: string }[] };
const ASK_AGAIN_MS = 4000;

/** What each refusal says, under the button; Try again stays the button. */
const FAILED: Record<Failure, string> = {
  cancelled: 'Sign-in cancelled',
  signin_failed: 'Sign-in did not finish',
  signed_out: 'Signed out',
  suspended: 'Account suspended',
  signing_out: 'Last sign-out not finished',
  unavailable: 'Handline unreachable',
  no_team: 'No team on this account',
  approval_required: 'Waiting for approval',
  approval_refused: 'Approval refused',
  approval_expired: 'Approval expired',
  approval_ended: 'Approval ended',
  join_failed: 'The team did not open',
  expired: 'This link expired', // copy-ok: the agreed design's expired line
  no_link: 'The team did not open',
  bad_request: 'The team did not open',
};

export function SignInStep({ next }: { next: () => void }) {
  const run = useFirstRun();
  const approvalPath = useApprovalPath();
  const page = <SignInPage next={next} />;
  return run.team && !approvalPath ? <HandoffStep team={run.team} next={next} fallback={page} /> : page;
}

function SignInPage({ next }: { next: () => void }) {
  const run = useFirstRun();
  const name = run.team?.name ?? '';
  const [email, setEmail] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [signing, setSigning] = useState(false);
  const [failed, setFailed] = useState<Failure | null>(null);
  const [approval, setApproval] = useState<Approval | null>(null);
  const live = useRef(true);
  const ownsApproval = useRef(false);
  const approvalGeneration = useRef(0);
  useEffect(() => {
    hideBack(!!approval);
    return () => hideBack(false);
  }, [approval]);
  // Leaving the page (Back included) ends an approval still asked.
  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
      if (ownsApproval.current) void shell()?.accountCancelApproval?.();
    };
  }, []);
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
        setSigning(true);
        const s = await api.accountSignIn().finally(() => setSigning(false));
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
      if (t.status === 'approval') return await waitForApproval(t, api);
      setTeam({ id: t.id, name });
      next();
    } finally {
      setBusy(false);
    }
  };
  // The new Mac's number is shown while an approver can match it; with none online it asks again quietly until one is.
  const waitForApproval = async (
    t: Extract<Awaited<ReturnType<NonNullable<ShellApi['accountOpenTeam']>>>, { status: 'approval' }>,
    api: Partial<ShellApi>,
  ) => {
    ownsApproval.current = true;
    const generation = ++approvalGeneration.current;
    let ask = t;
    setApproval(ask);
    while (ask.approvers.length === 0 && live.current && generation === approvalGeneration.current) {
      await new Promise((r) => setTimeout(r, ASK_AGAIN_MS));
      if (!live.current || generation !== approvalGeneration.current) return;
      const again = await api.accountOpenTeam!(run.team?.id);
      if (!live.current || generation !== approvalGeneration.current) return;
      if (!again.ok || again.status !== 'approval') return finish(again);
      ask = again;
      setApproval(ask);
    }
    if (!api.accountWaitForApproval) return;
    const result = await api.accountWaitForApproval();
    if (generation === approvalGeneration.current) finish(result);
  };
  useEffect(() => {
    const approval = takeApproval();
    const api = shell();
    if (approval && api) void waitForApproval(approval, api);
  });
  const finish = (t: Awaited<ReturnType<NonNullable<ShellApi['accountOpenTeam']>>>) => {
    if (!live.current) return;
    setApproval(null);
    if (!t.ok || t.status !== 'approval') ownsApproval.current = false;
    if (!t.ok) return setFailed(t.code);
    if (t.status === 'approval') return;
    if (t.status === 'offline') toast(`${name || 'Team'} offline`);
    setTeam({ id: t.id, name });
    next();
  };
  const cancelApproval = () => {
    approvalGeneration.current++;
    setApproval(null);
    ownsApproval.current = false;
    void shell()?.accountCancelApproval?.();
  };
  const otherAccount = () => {
    cancelApproval();
    void shell()
      ?.accountSignOut?.()
      .then(() => setEmail(null));
  };
  const joinOnly = run.byLink && !!email;
  const button = buttonOf({ failed: !!failed, email, joinOnly });
  const notNow = () => {
    setTeam(null);
    closeFirstRun();
  };
  const stopSignIn = () => void shell()?.accountSignInCancel?.();
  if (signing) return <BrowserWait cancel={stopSignIn} />;
  if (approval) return <ApprovalPage approval={approval} email={email} cancel={cancelApproval} other={otherAccount} />;
  const title = joinOnly ? `Join ${name || 'the team'}` : name ? `Sign in to open ${name}` : 'Join a team';
  return (
    <div className="flex w-full max-w-md flex-col items-center gap-5">
      <TownPicture />
      <StepHead
        title={title}
        line={email ? `Signed in as ${email}` : 'Sign in with the account your invite went to' /* copy-ok: the agreed design's words */}
      />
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
        {!email && shell()?.joinCluster && (
          <button
            type="button"
            onClick={() => void joinWithLink()}
            className="flex items-center gap-1.5 text-sm text-muted hover:text-fg hover:underline"
          >
            <Link2 size={14} />
            Have a link? Paste it
          </button>
        )}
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

/** While the browser sign-in runs: where to look, and the way out. */
function BrowserWait({ cancel }: { cancel: () => void }) {
  return (
    <div className="flex w-full max-w-md flex-col items-center gap-5">
      <TownPicture />
      <StepHead
        title="Finish signing in in your browser"
        line="A Handline sign-in page opened in your browser" /* copy-ok: the agreed design's words */
      />
      <span role="status" className="flex items-center gap-2 text-sm text-muted">
        <Spinner size={12} />
        Waiting
      </span>
      <Button variant="ghost" onClick={cancel}>
        Cancel
      </Button>
    </div>
  );
}

/** This new Mac's number, to match on a device the person already uses; with none online, only where to look. */
function ApprovalPage({
  approval,
  email,
  cancel,
  other,
}: {
  approval: Approval;
  email: string | null;
  cancel: () => void;
  other: () => void;
}) {
  const none = approval.approvers.length === 0;
  const where = approval.approvers.map((a) => a.name).join(' or ');
  return (
    <div className="flex w-full max-w-md flex-col items-center gap-5">
      <Laptop size={40} className="text-muted" />
      <StepHead
        title="Approve on your other Mac"
        line={
          none ? (
            <>
              {/* copy-ok: the agreed design's words */}
              Open Handline on a Mac where you&apos;re signed in as <b className="font-semibold text-fg">{email ?? 'your account'}</b>
            </>
          ) : (
            <>
              Open Handline on <b className="font-semibold text-fg">{where}</b> and check it shows this number
            </>
          )
        }
      />
      {!none && (
        <>
          <span className="text-lg font-semibold tracking-widest tabular-nums">{approval.code.replace(/^(\d{3})(\d+)$/, '$1 $2')}</span>
          <span role="status" className="flex items-center gap-2 text-sm text-muted">
            <Spinner size={12} />
            Joining
          </span>
        </>
      )}
      {none && (
        <span role="status" className="flex items-center gap-2 text-sm text-muted">
          <Spinner size={12} />
          Waiting for one to come online
        </span>
      )}
      <div className="flex flex-col items-center gap-2">
        <Button icon={<X />} onClick={cancel}>
          Cancel
        </Button>
        <Button variant="ghost" onClick={other}>
          Use another account
        </Button>
      </div>
    </div>
  );
}
