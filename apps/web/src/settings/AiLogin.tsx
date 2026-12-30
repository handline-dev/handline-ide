// A vendor's own login on this Mac, a row at the top of the Accounts card, only when something needs doing.
import { toolName } from '@handline/app-data';
import type { ReactNode } from 'react';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useAiTools } from '#src/onboarding/data/progress.ts';
import type { AiRow } from '#src/onboarding/data/steps.ts';
import { Button } from '#src/ui/Button.tsx';
import { InstallButton, Installing } from '#src/install/install.tsx';
import { useLoginWindow } from '#src/usage/LoginSteps.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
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

/** A vendor's row at the top of the Accounts card. */
function Notice({ vendor, children }: { vendor: string; children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center gap-3 p-4 text-sm text-fg">
      <ToolLogo tool={vendor} size={16} brand />
      {children}
    </div>
  );
}

/** A login found here, used as it is by its Use. */
function Found({ vendor, v }: { vendor: 'claude' | 'codex'; v: ReturnType<typeof useVendor> }) {
  const mac = useMasterWord();
  return (
    <Notice vendor={vendor}>
      <span className="min-w-0 flex-1">
        {toolName(vendor)} <span className="text-muted">· login found on {mac.inline}</span>
      </span>
      <Button disabled={v.busy} onClick={v.act}>
        Use
      </Button>
    </Notice>
  );
}

/** A row when Claude Code is missing or a login of it found here is not used yet; else nothing. */
export function ClaudeNotice() {
  const v = useVendor('claude');
  const r = v.row;
  if (!r) return null;
  if (!r.installed)
    return (
      <Notice vendor="claude">
        <span className="min-w-0 flex-1">Claude Code is not installed</span>
        <InstallButton tool="claude">Install</InstallButton>
        <Installing tool="claude" />
      </Notice>
    );
  return r.state === 'found' && r.adoptable ? <Found vendor="claude" v={v} /> : null;
}

/** A row when a Codex login found here is not used yet; else nothing. */
export function CodexNotice() {
  const v = useVendor('codex');
  return v.row?.state === 'found' && v.row.adoptable ? <Found vendor="codex" v={v} /> : null;
}
