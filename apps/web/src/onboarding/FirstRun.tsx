// The first run as one full window: a step at a time, centred, with the path's bars at the top and Back at the top left. Then the app,
// where someone on their own picks the folder (FolderStart.tsx) and Get started lists what is left (GetStarted.tsx).
import { ChevronLeft } from 'lucide-react';
import type { ReactNode } from 'react';
import { goPage } from '#src/layout/openTab.tsx';
import { spaceOf } from '#src/connection/clusters.tsx';
import {
  closeFirstRun,
  firstRunNow,
  goStep,
  nextOf,
  stepsOf,
  useBackHidden,
  useFirstRun,
  type FirstStep,
} from '#src/onboarding/data/firstRun.ts';
import { PermissionsStep } from '#src/onboarding/PermissionsStep.tsx';
import { SignInStep } from '#src/onboarding/SignInStep.tsx';
import { ViewStep, WelcomeStep } from '#src/onboarding/WelcomeSteps.tsx';
import { useLayer } from '#src/ui/layers.tsx';

/** Mounted once at the root; shows while the first run has a step. */
export function FirstRun() {
  const run = useFirstRun();
  return run.at ? <Frame at={run.at} /> : null;
}

function Frame({ at }: { at: FirstStep }) {
  useLayer({ mustAnswer: true, cover: 'drag' });
  const run = useFirstRun();
  const steps = stepsOf(run);
  // The bars count the steps after Welcome, which shows none.
  const barred = steps.filter((s) => s !== 'welcome');
  const index = steps.indexOf(at);
  const approving = useBackHidden();
  const back = index > 0 && !approving ? () => goStep(steps[index - 1]) : null;
  const next = () => {
    const to = nextOf(firstRunNow(), at);
    if (to) return goStep(to);
    // The sign-in step keeps the team it opened, landed on now.
    const { path, team } = firstRunNow();
    closeFirstRun();
    if ((path === 'invite' || path === 'link') && team?.id) goPage(spaceOf(team.id, 'welcome'), team.name);
  };
  return (
    <div className="fixed inset-0 z-50 flex flex-col bg-bg text-fg">
      <div className="relative flex h-10 shrink-0 items-center justify-center">
        {at !== 'welcome' && barred.length > 1 && <Bars of={barred.length} at={barred.indexOf(at)} />}
      </div>
      <div className="flex h-8 shrink-0 items-center px-4">
        {back && (
          <button type="button" onClick={back} className="flex items-center gap-1 text-sm text-muted hover:text-fg">
            <ChevronLeft size={14} />
            Back
          </button>
        )}
      </div>
      <div className="flex min-h-0 flex-1 flex-col items-center justify-center overflow-y-auto px-6 pb-16">
        {at === 'welcome' && <WelcomeStep />}
        {at === 'signin' && <SignInStep next={next} />}
        {at === 'view' && <ViewStep next={next} />}
        {at === 'permissions' && <PermissionsStep next={next} />}
      </div>
    </div>
  );
}

/** Where the step is of the path: lit up to it. */
function Bars({ of, at }: { of: number; at: number }) {
  return (
    <div role="progressbar" aria-valuemin={1} aria-valuemax={of} aria-valuenow={at + 1} className="flex gap-1.5">
      {Array.from({ length: of }, (_, i) => (
        <span key={i} className={`h-1 w-9 rounded-full ${i <= at ? 'bg-accent' : 'bg-border'}`} />
      ))}
    </div>
  );
}

/** A step's title and its one line under it, centred. */
export function StepHead({ title, line }: { title: ReactNode; line?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-1 text-center">
      <h1 className="font-semibold">{title}</h1>
      {line && <p className="text-sm text-muted">{line}</p>}
    </div>
  );
}

/** The Town picture the first steps open with. */
export function TownPicture() {
  return (
    <img
      src={`${import.meta.env.BASE_URL}first/town.png`}
      alt=""
      className="aspect-video max-h-48 w-full max-w-md rounded-lg border border-border object-cover"
    />
  );
}
