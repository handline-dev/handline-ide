// This Mac's grants every agent relies on, as macOS says them (the Mac app's shell reads them); Fix on a missing one asks macOS again
// and opens its System Settings pane. Read again when the window comes back to the front. Nothing off the Mac app.
import { Check, Shield, X } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { shell } from '#src/shell.ts';
import { Button } from '#src/ui/Button.tsx';
import { toast } from '#src/ui/toast.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

type Grant = 'screen' | 'accessibility' | 'notifications';
const WORD: Record<Grant, string> = { screen: 'Screen Recording', accessibility: 'Accessibility', notifications: 'Notifications' };

function useMacAccess() {
  const [access, setAccess] = useState<{ screen?: boolean; accessibility?: boolean } | null>(null);
  const read = useCallback(() => {
    void shell()
      ?.macAccess?.()
      .then((r) => r.ok && setAccess(r.access))
      .catch(() => undefined); // an unread grant shows no row; the next focus reads again
  }, []);
  useEffect(() => {
    read();
    window.addEventListener('focus', read);
    return () => window.removeEventListener('focus', read);
  }, [read]);
  return access;
}

export function MacAccessRows() {
  const access = useMacAccess();
  const { notify, askNotify } = useOnboarding();
  if (!access || access.screen === undefined) return null;
  const granted: Record<Grant, boolean | undefined> = {
    screen: access.screen,
    accessibility: access.accessibility,
    notifications: notify === 'unsupported' ? undefined : notify === 'granted',
  };
  return (
    <Section title="This Mac (all agents)">
      {(Object.keys(WORD) as Grant[]).map((g) =>
        granted[g] === undefined ? null : (
          <GrantRow key={g} grant={g} on={granted[g]} ask={g === 'notifications' && notify === 'default' ? askNotify : undefined} />
        ),
      )}
    </Section>
  );
}

/** The shell's refusal, when its answer is one. */
const refusal = (r: unknown) =>
  (r as { ok?: boolean; message?: string } | undefined)?.ok === false ? (r as { message: string }).message : null;

/** `ask`: a page's own request in place of the shell's Fix (notifications not asked yet). */
function GrantRow({ grant, on, ask }: { grant: Grant; on: boolean; ask?: () => Promise<unknown> }) {
  const [busy, setBusy] = useState(false);
  const fix = () => {
    setBusy(true);
    void (ask ? ask() : (shell()?.fixMacAccess?.({ access: grant }) ?? Promise.resolve()))
      .then((r) => {
        const refused = refusal(r);
        if (refused) toast(`Not opened: ${refused}`, { tone: 'warning' });
      })
      .catch((e: unknown) => toastFailed('Not opened', e))
      .finally(() => setBusy(false));
  };
  return (
    <Row
      label={WORD[grant]}
      end={
        !on && (
          <Button variant="primary" icon={<Shield />} busy={busy} onClick={fix}>
            Fix
          </Button>
        )
      }
    >
      {on ? (
        <span className="flex items-center gap-1.5 text-success">
          <Check size={14} />
          Granted
        </span>
      ) : (
        <span className="flex items-center gap-1.5 text-danger">
          <X size={14} />
          Not granted
        </span>
      )}
    </Row>
  );
}
