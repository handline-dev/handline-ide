// The first run's Welcome (join a team or start on my own) and Town or IDE.
import { ArrowRight, ChevronRight, Laptop, Link2, UserPlus } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { appMode, setAppMode, type AppMode } from '#src/layout/appMode.ts';
import { pickPath, useFirstRun, type FirstPath } from '#src/onboarding/data/firstRun.ts';
import { StepHead, TownPicture } from '#src/onboarding/FirstRun.tsx';
import { useMacGrants } from '#src/settings/data/macGrants.ts';
import { joinWithLink } from '#src/connection/join.tsx';
import { shell } from '#src/shell.ts';
import { Button } from '#src/ui/Button.tsx';

const START: { path: FirstPath; icon: ReactNode; name: string; line: string }[] = [
  { path: 'invite', icon: <UserPlus size={16} />, name: 'Join my team', line: 'Invited, or on another Mac' },
  { path: 'own', icon: <Laptop size={16} />, name: 'Start on my own', line: 'No Handline account needed' },
];

export function WelcomeStep() {
  const grants = useMacGrants();
  // Joining needs the Mac app's account sign-in; elsewhere only a team of one's own can start.
  const paths = shell()?.accountSignIn ? START : START.filter((s) => s.path === 'own');
  return (
    <div className="flex w-full max-w-lg flex-col items-center gap-5">
      <TownPicture />
      <StepHead title="Welcome to Handline" line="How do you want to start?" />
      <div className="grid w-full auto-cols-fr grid-flow-col gap-2">
        {paths.map((s) => (
          <button
            key={s.path}
            type="button"
            onClick={() => pickPath(s.path, { permissions: grants.missing.length > 0 })}
            className="flex items-center gap-3 rounded-md border border-border px-3 py-3 text-left hover:bg-hover/30"
          >
            <span className="shrink-0 text-muted">{s.icon}</span>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="text-sm font-medium">{s.name}</span>
              <span className="truncate text-xs text-muted">{s.line}</span>
            </span>
            <ChevronRight size={14} className="shrink-0 text-muted" />
          </button>
        ))}
      </div>
      {shell()?.joinCluster && (
        <button
          type="button"
          onClick={() => void joinWithLink()}
          className="flex items-center gap-1.5 text-sm text-muted hover:text-fg hover:underline"
        >
          <Link2 size={14} />
          Join a cluster
        </button>
      )}
    </div>
  );
}

const VIEWS: { mode: AppMode; name: string; line: string; picture: string }[] = [
  { mode: 'town', name: 'Town', line: 'An office you walk around in', picture: `${import.meta.env.BASE_URL}first/town.png` },
  // eslint-disable-next-line handline/copy -- the owner-approved words
  { mode: 'ide', name: 'IDE', line: 'A work window: chats, tasks and code', picture: `${import.meta.env.BASE_URL}first/ide.png` },
];

export function ViewStep({ next }: { next: () => void }) {
  const run = useFirstRun();
  const [mode, setMode] = useState<AppMode>(appMode());
  const pick = () => {
    setAppMode(mode);
    next();
  };
  return (
    <div className="flex w-full max-w-2xl flex-col items-center gap-5">
      <StepHead
        // eslint-disable-next-line handline/copy -- the owner-approved words
        title={`How do you want to see ${run.team?.name || 'your team'}?`}
        // eslint-disable-next-line handline/copy -- the owner-approved words
        line="Switch any time at the bottom of the window"
      />
      <div role="radiogroup" aria-label="View" className="grid w-full grid-cols-2 gap-4">
        {VIEWS.map((v) => (
          <button
            key={v.mode}
            type="button"
            role="radio"
            aria-checked={mode === v.mode}
            onClick={() => setMode(v.mode)}
            className="flex flex-col gap-2 text-left"
          >
            <img
              src={v.picture}
              alt=""
              className={`aspect-video w-full rounded-lg border-2 object-cover object-left-top ${mode === v.mode ? 'border-accent' : 'border-border'}`}
            />
            <span className="flex items-start gap-2">
              <span
                className={`mt-0.5 flex size-3.5 shrink-0 items-center justify-center rounded-full border ${mode === v.mode ? 'border-accent' : 'border-muted'}`}
              >
                {mode === v.mode && <span className="size-2 rounded-full bg-accent" />}
              </span>
              <span className="flex flex-col">
                <span className="text-sm font-medium">{v.name}</span>
                <span className="text-xs text-muted">{v.line}</span>
              </span>
            </span>
          </button>
        ))}
      </div>
      <Button variant="primary" size="lg" icon={<ArrowRight />} iconEnd className="w-full max-w-xs" onClick={pick}>
        Continue
      </Button>
    </div>
  );
}
