// The setup: the first screen picks the mode (ModePick.tsx), then the steps in a modal over it, each with Later; Continue on the setup
// card and in Settings reopens it where it stopped.
import { DialogPopup, Scrim } from '#src/ui/Scrim.tsx';
import { Dialog } from '@base-ui/react/dialog';
import { dismissesBy, useLayer } from '#src/ui/layers.tsx';
import { closeOnboarding, useOnboarding, useOnboardingOpen } from '#src/onboarding/data/progress.ts';
import { STEPS } from '#src/onboarding/data/steps.ts';
import { AgentStep, FirstStart } from '#src/onboarding/AgentStep.tsx';
import { ModePick } from '#src/onboarding/ModePick.tsx';
import { ProjectStep } from '#src/onboarding/ProjectStep.tsx';
import { AiStep } from '#src/onboarding/Steps.tsx';
import { BringStep } from '#src/onboarding/BringStep.tsx';
import { NavContext, type Nav } from '#src/onboarding/StepView.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { useRef, type RefObject } from 'react';

/** Mounted once at the root: it opens the first screen on first launch, so it runs whether anything is open or not. */
export function Onboarding() {
  const ob = useOnboarding();
  const open = useOnboardingOpen();
  const narrow = useNarrow();
  const root = useRef<HTMLDivElement>(null);
  return (
    <>
      <ModePick resumeStep={ob.done.ai ? 1 : 0} />
      <FirstStart />
      <Dialog.Root open={open} onOpenChange={dismissesBy(() => void closeOnboarding())}>
        <Dialog.Portal>
          <Layer open={open} step={ob.step} goTo={ob.goTo} root={root} />
          <Scrim />
          <Dialog.Viewport ref={root} className={`fixed inset-0 z-50 flex items-center justify-center ${narrow ? '' : 'p-4'}`}>
            <Body ob={ob} />
          </Dialog.Viewport>
        </Dialog.Portal>
      </Dialog.Root>
    </>
  );
}

/** Back goes one step back, and closes it on the first step. */
function Layer({
  open,
  step,
  goTo,
  root,
}: {
  open: boolean;
  step: number;
  goTo: (step: number) => void;
  root: RefObject<HTMLElement | null>;
}) {
  useLayer({
    on: open,
    close: () => void closeOnboarding(),
    back: () => (step > 0 ? goTo(step - 1) : void closeOnboarding()),
    cover: 'still',
    root,
  });
  return null;
}

function Body({ ob }: { ob: ReturnType<typeof useOnboarding> }) {
  const narrow = useNarrow();
  // Bring your setup is left out when there is nothing to bring; only it can be, so a step not shown is the one after it.
  const shown = STEPS.filter((s) => s !== 'bring' || ob.bringShown);
  const id = shown.includes(STEPS[ob.step]) ? STEPS[ob.step] : 'project';
  const at = shown.indexOf(id);
  const go = (to: number) => ob.goTo(STEPS.indexOf(shown[to]));
  const nav: Nav = {
    index: at,
    total: shown.length,
    back: at > 0 ? () => go(at - 1) : null,
    next: () => (at === shown.length - 1 ? closeOnboarding() : go(at + 1)),
  };
  return (
    <DialogPopup
      style={narrow ? undefined : { width: 560, maxHeight: 640 }}
      className={`flex bg-bg text-fg outline-none transition duration-150 data-[ending-style]:opacity-0 data-[starting-style]:opacity-0 ${
        narrow ? 'size-full flex-col' : 'max-h-full max-w-full overflow-hidden rounded-lg border border-border shadow-popover'
      }`}
    >
      <NavContext.Provider value={nav}>
        {id === 'ai' && <AiStep />}
        {id === 'bring' && <BringStep onPass={ob.passBring} />}
        {id === 'project' && <ProjectStep />}
        {id === 'agent' && <AgentStep />}
      </NavContext.Provider>
    </DialogPopup>
  );
}
