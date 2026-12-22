// The first run's Mac permissions: a row per grant Settings > Permissions lists, Allow all walks them in turn, then Continue.
import { ArrowRight, Bell, Check, Monitor, ShieldCheck } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { StepHead } from '#src/onboarding/FirstRun.tsx';
import { askGrant, GRANT_WORDS, GRANTS, type Grant, useGrantWalk, useMacGrants } from '#src/settings/data/macGrants.ts';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

const ICONS: Record<Grant, ReactNode> = { notifications: <Bell size={16} />, screen: <Monitor size={16} /> };
// eslint-disable-next-line handline/copy -- the owner-approved words
const TURN_ON = 'Turn on Handline in the list that opened';
const COUNT = ['None', 'One', 'Two', 'Three', 'Four'];

export function PermissionsStep({ next }: { next: () => void }) {
  const grants = useMacGrants();
  const { walk, pending, allowAll, stop } = useGrantWalk(grants);
  const allOn = grants.missing.length === 0;
  const skip = () => {
    stop();
    next();
  };
  return (
    <div className="flex w-full max-w-md flex-col items-center gap-5">
      <StepHead
        // eslint-disable-next-line handline/copy -- the owner-approved words
        title="Let your team work on this Mac"
        line={`${COUNT[GRANTS.length] ?? GRANTS.length} Mac permissions, asked once`}
      />
      <div className="flex w-full flex-col gap-2">
        {GRANTS.map((g) => (
          <GrantRow key={g} grant={g} grants={grants} pending={pending(g)} walking={!!walk} />
        ))}
      </div>
      <div className="flex w-full flex-col items-center gap-3">
        {allOn ? (
          <Button variant="primary" size="lg" icon={<ArrowRight />} iconEnd className="w-full" onClick={next}>
            Continue
          </Button>
        ) : walk ? (
          <Button variant="primary" size="lg" icon={<Spinner />} iconEnd className="w-full" progress={(walk.n - 1) / walk.of}>
            {walk.n} of {walk.of}
          </Button>
        ) : (
          <Button variant="primary" size="lg" icon={<ShieldCheck />} iconEnd className="w-full" onClick={() => void allowAll()}>
            Allow all
          </Button>
        )}
        {!allOn &&
          (walk && pending(walk.at) ? (
            <p className="text-xs text-muted">
              {TURN_ON} ·{' '}
              <button type="button" onClick={skip} className="font-medium text-fg hover:underline">
                Skip
              </button>
            </p>
          ) : (
            <Button variant="ghost" disabled={!!walk} onClick={skip}>
              Not now
            </Button>
          ))}
      </div>
    </div>
  );
}

type Grants = ReturnType<typeof useMacGrants>;

function GrantRow({ grant, grants, pending, walking }: { grant: Grant; grants: Grants; pending: boolean; walking: boolean }) {
  const [busy, setBusy] = useState(false);
  const press = () => {
    setBusy(true);
    void askGrant(grant, grants, { wait: false })
      .catch((e: unknown) => toastFailed('Not opened', e))
      .finally(() => setBusy(false));
  };
  return (
    <div className="flex items-center gap-3 rounded-md border border-border px-3 py-2.5">
      <span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-selected text-accent">{ICONS[grant]}</span>
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="text-sm font-medium">{GRANT_WORDS[grant].word}</span>
        <span className="truncate text-xs text-muted">{GRANT_WORDS[grant].for}</span>
      </span>
      {grants.on[grant] ? (
        <span className="flex items-center gap-1 text-xs text-success">
          <Check size={14} />
          On
        </span>
      ) : pending ? (
        <span className="flex items-center gap-1.5 text-xs text-muted">
          <Spinner />
          In System Settings
        </span>
      ) : (
        <Button size="sm" busy={busy} disabled={walking} onClick={press}>
          Allow
        </Button>
      )}
    </div>
  );
}
