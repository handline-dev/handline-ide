/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > Permissions: this Mac's grants the app asks for, each On or Off with its own button, and Allow all while two or more are off,
// which asks for each in turn (Notifications in the app, then Screen Recording and Accessibility in the helper's window, read again on the way back).
import { Bell, Check, Monitor, MousePointerClick, ShieldCheck, X } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { askGrant, GRANT_WORDS, GRANTS_LISTED, type Grant, useGrantWalk, useMacGrants } from '#src/settings/data/macGrants.ts';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

type Grants = ReturnType<typeof useMacGrants>;

const ICON: Record<Grant, ReactNode> = {
  screen: <Monitor size={16} />,
  accessibility: <MousePointerClick size={16} />,
  notifications: <Bell size={16} />,
};

export function PermissionsTab() {
  const grants = useMacGrants();
  const { walk, allowAll } = useGrantWalk(grants);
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
    <SettingsPage keep="settings-permissions" title="Permissions" about="What this Mac lets Handline do for your agents." action={action}>
      <Section title="This Mac" icon={<ShieldCheck size={16} />}>
        {GRANTS_LISTED.filter((g) => grants.asked.includes(g)).map((g) => (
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
    void askGrant(grant, grants, { wait: false })
      .catch((e: unknown) => toastFailed('Not opened', e))
      .finally(() => setBusy(false));
  };
  return (
    <Row
      label={
        <span className="flex items-center gap-2">
          <span className="text-muted">{ICON[grant]}</span>
          {GRANT_WORDS[grant].word}
        </span>
      }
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
              {grant === 'notifications' ? 'Allow' : 'Open System Settings'}
            </Button>
          </span>
        )
      }
    >
      {}
      <span className="text-muted">{pending ? 'Turn on Handline Computer Use in System Settings' : GRANT_WORDS[grant].for}</span>
    </Row>
  );
}
