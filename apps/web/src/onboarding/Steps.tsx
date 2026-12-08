// The Claude step: the login Handline will use, found or made here; it is passed over when one already works.
import { Plus } from 'lucide-react';
import { useState } from 'react';
import { Installing, useInstall } from '#src/install/install.tsx';
import { useAiTools } from '#src/onboarding/data/progress.ts';
import { Choice, StepView, useStepNav } from '#src/onboarding/StepView.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { LoginCode } from '#src/onboarding/LoginCode.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

const VENDOR: Record<string, { name: string; mark: string; tone: string }> = {
  claude: { name: 'Claude Code', mark: 'CC', tone: 'bg-warning text-bg' },
  codex: { name: 'Codex', mark: 'CX', tone: 'bg-fg text-bg' },
};
export const vendorOf = (v: string) => VENDOR[v] ?? { name: v, mark: v.slice(0, 2).toUpperCase(), tone: 'bg-fg text-bg' };

export function Mark({ vendor, small }: { vendor: string; small?: boolean }) {
  const v = vendorOf(vendor);
  return (
    <span
      className={`flex shrink-0 items-center justify-center rounded-sm font-semibold ${v.tone} ${small ? 'size-4 text-xs' : 'size-7 text-xs'}`}
    >
      {v.mark}
    </span>
  );
}

const Dot = ({ on }: { on: boolean }) => <span className={`size-2 rounded-full ${on ? 'bg-success' : 'border border-muted'}`} />;

export function AiStep() {
  const nav = useStepNav();
  const ai = useAiTools();
  const [code, setCode] = useState<string | null>(null);
  const [started, setStarted] = useState<{ account: string; loginId: string } | null>(null);
  const row = ai.rows[0];
  const install = useInstall(row?.vendor ?? 'claude');
  const run = (p: Promise<unknown>) => p.catch((e: unknown) => toastFailed('Not signed in', e));
  const logIn = () =>
    run(
      ai.logIn(row?.vendor ?? 'claude').then((s) => {
        if (!s) return;
        if (s.deviceCode) setCode(s.deviceCode);
        else setStarted({ account: s.account, loginId: s.loginId });
        window.open(s.url, '_blank', 'noopener,noreferrer');
      }),
    );
  const ready = row?.state === 'ready';
  const found = row?.state === 'found';
  const primary = ready
    ? { label: 'Next', onClick: nav.next }
    : found && row.source
      ? {
          label: 'Use it',
          busy: ai.busy,
          onClick: () => void (row.adoptable ? run(ai.adopt(row.vendor, row.source!)) : logIn()),
        }
      : row && !row.installed
        ? { label: 'Install Claude Code', busy: install.running, onClick: install.start }
        : { label: 'Sign in', busy: ai.busy || row?.state === 'logging_in', onClick: () => void logIn() };
  return (
    <StepView title="Sign in to Claude" primary={primary}>
      {ai.loading && <Spinner size={16} className="text-muted" />}
      {row && (ready || found || row.state === 'logging_in') && (
        <Choice
          picked={ready || found}
          icon={<Dot on={ready} />}
          name={ready ? 'Claude account' : found ? 'Claude account found' : 'Finish signing in in your browser'}
          note={row.email ?? undefined}
        />
      )}
      {row?.installed && !ready && row.state !== 'logging_in' && (
        <Choice picked={false} icon={<Plus />} name={found ? 'Sign in with another account' : 'Sign in'} onPick={() => void logIn()} />
      )}
      {row && <Installing tool={row.vendor} />}
      {code && (
        <p className="text-xs text-muted">
          Code: <code className="font-mono text-fg">{code}</code>
        </p>
      )}
      {started && <LoginCode account={started.account} loginId={started.loginId} />}
    </StepView>
  );
}
