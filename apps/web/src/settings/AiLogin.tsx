// A vendor's own login on this Mac, where it is used: Claude's in one line over the Accounts list, only when something needs doing;
// Codex's on its row in Tools. A found login is used as it is; a missing one is logged in once in the browser.
import { useAccounts } from '@handline/app-data';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useAiTools } from '#src/onboarding/data/progress.ts';
import type { AiRow } from '#src/onboarding/data/steps.ts';
import { Button } from '#src/ui/Button.tsx';
import { InstallButton, Installing } from '#src/install/install.tsx';
import { useLoginWindow } from '#src/usage/LoginSteps.tsx';
import { CancelLogin } from '#src/usage/LoginNeed.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';

function useVendor(vendor: string) {
  const ai = useAiTools();
  const login = useLoginWindow();
  const row: AiRow | undefined = ai.rows.find((r) => r.vendor === vendor);
  const logIn = () => void login.open({ vendor, account: row?.account ?? undefined });
  const act = () =>
    row?.state === 'found' && row.source && row.adoptable
      ? void ai.adopt(vendor, row.source).catch((e: unknown) => toastFailed('Not logged in', e))
      : logIn();
  return { row, busy: ai.busy || login.busy, act, logIn };
}

/** Over the Accounts list: one line when Claude Code is missing or a login of it found here is not used yet; else nothing. */
export function ClaudeNotice() {
  const v = useVendor('claude');
  const mac = useMasterWord();
  const r = v.row;
  if (!r) return null;
  const missing = !r.installed;
  const found = r.state === 'found' && r.adoptable;
  if (!missing && !found) return null;
  return (
    <div className="flex flex-wrap items-center gap-3 text-sm text-fg">
      {missing ? 'Claude Code is not installed' : `Claude login found on ${mac.inline}`}
      {missing && <InstallButton tool="claude">Install</InstallButton>}
      {missing && <Installing tool="claude" />}
      {found && (
        <Button disabled={v.busy} onClick={v.act}>
          Use
        </Button>
      )}
    </div>
  );
}

/** On the codex row in Tools: its login state and the one button that fixes it. */
export function CodexLogin() {
  const v = useVendor('codex');
  const mac = useMasterWord();
  const accounts = useAccounts().data?.accounts;
  const r = v.row;
  const running = r?.state === 'logging_in' && accounts?.find((a) => a.name === r.account);
  if (!r?.installed) return null;
  return (
    <>
      <span className="text-xs text-muted">
        {r.state === 'ready' && (r.email ? `Logged in as ${r.email}` : 'Logged in')}
        {r.state === 'found' && `Login found on ${mac.inline}`}
        {r.state === 'none' && 'Not logged in'}
        {r.state === 'logging_in' && 'Logging in'}
      </span>
      {r.state === 'logging_in' && <Spinner className="text-muted" />}
      {running && <CancelLogin account={running} />}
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
    </>
  );
}
