// A vendor's own login on this Mac, where it is used: Claude's in one line over the Accounts list, only when something needs doing;
// Codex's on its row in Tools. A found login is used as it is; a missing one is logged in in the vendor's own login window.
import { toastFailed } from '#src/ui/toastFailed.ts';
import { SquareTerminal } from 'lucide-react';
import { useAiTools, type Login } from '#src/onboarding/data/progress.ts';
import { showLogin } from '#src/usage/LoginModal.tsx';
import type { AiRow } from '#src/onboarding/data/steps.ts';
import { Button } from '#src/ui/Button.tsx';
import { InstallButton, Installing } from '#src/install/install.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';

function useVendor(vendor: string) {
  const ai = useAiTools();
  const run = (go: () => Promise<unknown>) => void go().catch((e: unknown) => toastFailed('Not logged in', e));
  const logIn = () =>
    run(async () => {
      const r = await ai.logIn(vendor);
      if (r) showLogin(r.account, r.loginId, r.terminal);
    });
  const row: AiRow | undefined = ai.rows.find((r) => r.vendor === vendor);
  const act = () => (row?.state === 'found' && row.source && row.adoptable ? run(() => ai.adopt(vendor, row.source!)) : logIn());
  return { row, busy: ai.busy, login: ai.loginOf(vendor), act, logIn };
}

function Pending({ login }: { login: Login | null }) {
  return (
    login && (
      <Button
        size="sm"
        variant="ghost"
        icon={<SquareTerminal size={13} />}
        onClick={() => showLogin(login.account, login.loginId, login.terminal)}
      >
        Show
      </Button>
    )
  );
}

/** Over the Accounts list: one line when Claude Code is missing or a login of it found here is not used yet; else nothing. */
export function ClaudeNotice() {
  const v = useVendor('claude');
  const mac = useMasterWord();
  const r = v.row;
  if (!r) return null;
  const missing = !r.installed;
  const found = r.state === 'found' && r.adoptable;
  if (!missing && !found && r.state !== 'logging_in') return null;
  return (
    <div className="flex flex-wrap items-center gap-3 text-sm text-fg">
      {missing ? 'Claude Code is not installed' : r.state === 'logging_in' ? 'Logging in…' : `Claude login found on ${mac.inline}`}
      {missing && <InstallButton tool="claude">Install</InstallButton>}
      {missing && <Installing tool="claude" />}
      {found && (
        <Button disabled={v.busy} onClick={v.act}>
          Use
        </Button>
      )}
      {r.state === 'logging_in' && <Spinner className="text-muted" />}
      <Pending login={v.login} />
    </div>
  );
}

/** On the codex row in Tools: its login state and the one button that fixes it. */
export function CodexLogin() {
  const v = useVendor('codex');
  const mac = useMasterWord();
  const r = v.row;
  if (!r?.installed) return null;
  return (
    <>
      <span className="text-xs text-muted">
        {r.state === 'ready' && (r.email ? `Logged in as ${r.email}` : 'Logged in')}
        {r.state === 'found' && `Login found on ${mac.inline}`}
        {r.state === 'none' && 'Not logged in'}
      </span>
      {r.state === 'logging_in' && <Spinner className="text-muted" />}
      {(r.state === 'found' || r.state === 'none') && (
        <Button size="sm" disabled={v.busy} onClick={v.act}>
          {r.state === 'found' && r.adoptable ? 'Use' : 'Log in'}
        </Button>
      )}
      {r.state === 'ready' && (
        <Button size="sm" variant="ghost" disabled={v.busy} onClick={v.logIn}>
          Log in again
        </Button>
      )}
      <Pending login={v.login} />
    </>
  );
}
