// Settings > Permissions: this Mac's grants the app asks for, each On or Off with its own button, and Allow all while two or more are off,
// which asks for each in turn (Notifications in the app, then Screen Recording in System Settings, read again on the way back).
import { Check, ShieldCheck, X } from 'lucide-react';
import { useState } from 'react';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { type Grant, isOnNow, nextFocus, openPane, readScreen, refusal, useMacGrants } from '#src/settings/data/macGrants.ts';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toast } from '#src/ui/toast.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

const ROWS: Record<Grant, { word: string; for: string; button: string }> = {
  screen: { word: 'Screen Recording', for: 'Agents capture app windows', button: 'Open' },
  notifications: { word: 'Notifications', for: 'You hear when agents need you', button: 'Allow' },
};

type Grants = ReturnType<typeof useMacGrants>;

/** Asks for one grant: in the app where it still can, else its System Settings pane, then waits for the window to come back. */
async function ask(g: Grant, grants: Grants, { wait }: { wait: boolean }) {
  if (grants.asksInApp(g)) return grants.askNotify();
  const answer = await openPane(g);
  const refused = refusal(answer);
  if (!answer) return; // no shell to open it: nothing to wait for
  if (refused) {
    toast(`Not opened: ${refused}`, { tone: 'warning' });
    return;
  }
  if (wait) {
    await nextFocus();
    await readScreen();
  }
}

export function PermissionsTab() {
  const grants = useMacGrants();
  // Allow all's walk: the grant whose ask is open now, and where it is in the walk.
  const [walk, setWalk] = useState<{ at: Grant; n: number; of: number } | null>(null);
  const allowAll = async () => {
    const list = grants.missing;
    try {
      for (const [i, g] of list.entries()) {
        if (isOnNow(g)) continue;
        setWalk({ at: g, n: i + 1, of: list.length });
        await ask(g, grants, { wait: true });
      }
    } catch (e) {
      toastFailed('Not opened', e);
    } finally {
      setWalk(null);
    }
  };
  const action = walk ? (
    <Button variant="primary" icon={<Spinner />} progress={(walk.n - 1) / walk.of}>
      {walk.n} of {walk.of}
    </Button>
  ) : (
    grants.missing.length >= 2 && (
      <Button variant="primary" icon={<ShieldCheck size={14} />} onClick={() => void allowAll()}>
        Allow all
      </Button>
    )
  );
  return (
    <SettingsPage keep="settings-permissions" title="Permissions" action={action}>
      <Section title="This Mac">
        {(['screen', 'notifications'] as const).map((g) => (
          <GrantRow key={g} grant={g} grants={grants} pending={walk?.at === g && !grants.asksInApp(g)} walking={!!walk} />
        ))}
      </Section>
    </SettingsPage>
  );
}

/** `pending`: Allow all has its System Settings pane open now. */
function GrantRow({ grant, grants, pending, walking }: { grant: Grant; grants: Grants; pending: boolean; walking: boolean }) {
  const [busy, setBusy] = useState(false);
  const on = grants.on[grant];
  const press = () => {
    setBusy(true);
    void ask(grant, grants, { wait: false })
      .catch((e: unknown) => toastFailed('Not opened', e))
      .finally(() => setBusy(false));
  };
  return (
    <Row
      label={ROWS[grant].word}
      end={
        on ? (
          <span className="flex items-center gap-1 text-success">
            <Check size={14} />
            On
          </span>
        ) : (
          <span className="flex items-center gap-3">
            {pending ? (
              <Spinner className="text-muted" />
            ) : (
              <span className="flex items-center gap-1 text-danger">
                <X size={14} />
                Off
              </span>
            )}
            <Button busy={busy} disabled={walking} onClick={press}>
              {ROWS[grant].button}
            </Button>
          </span>
        )
      }
    >
      <span className="text-muted">{pending ? 'Turn Handline on in System Settings' : ROWS[grant].for}</span>
    </Row>
  );
}
