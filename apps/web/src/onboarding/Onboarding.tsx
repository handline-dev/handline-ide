// The first run's full window (FirstRun.tsx), the first workspace's start, and Bring your setup's modal, opened from Settings > Onboarding.
import { DialogPopup, Scrim } from '#src/ui/Scrim.tsx';
import { Dialog } from '@base-ui/react/dialog';
import { dismissesBy, useLayer } from '#src/ui/layers.tsx';
import { closeOnboarding, useOnboarding, useOnboardingOpen } from '#src/onboarding/data/progress.ts';
import { FirstChat } from '#src/onboarding/FirstChat.tsx';
import { FirstStart } from '#src/onboarding/FirstStart.tsx';
import { FirstRun } from '#src/onboarding/FirstRun.tsx';
import { BringStep } from '#src/onboarding/BringStep.tsx';
import { NavContext, type Nav } from '#src/onboarding/StepView.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { useRef, type RefObject } from 'react';

const NAV: Nav = { index: 0, total: 1, back: null, next: closeOnboarding };

/** Mounted once at the root: it opens the first screen on first launch, so it runs whether anything is open or not. */
export function Onboarding() {
  const ob = useOnboarding();
  const open = useOnboardingOpen();
  const narrow = useNarrow();
  const root = useRef<HTMLDivElement>(null);
  return (
    <>
      <FirstRun />
      <FirstStart />
      <FirstChat />
      <Dialog.Root open={open} onOpenChange={dismissesBy(() => void closeOnboarding())}>
        <Dialog.Portal>
          <Layer open={open} root={root} />
          <Scrim />
          <Dialog.Viewport ref={root} className={`fixed inset-0 z-50 flex items-center justify-center ${narrow ? '' : 'p-4'}`}>
            <DialogPopup
              style={narrow ? undefined : { width: 560, maxHeight: 640 }}
              className={`flex bg-bg text-fg outline-none transition duration-150 data-[ending-style]:opacity-0 data-[starting-style]:opacity-0 ${
                narrow ? 'size-full flex-col' : 'max-h-full max-w-full overflow-hidden rounded-lg border border-border shadow-popover'
              }`}
            >
              <NavContext.Provider value={NAV}>
                <BringStep onPass={ob.passBring} />
              </NavContext.Provider>
            </DialogPopup>
          </Dialog.Viewport>
        </Dialog.Portal>
      </Dialog.Root>
    </>
  );
}

function Layer({ open, root }: { open: boolean; root: RefObject<HTMLElement | null> }) {
  useLayer({ on: open, close: () => void closeOnboarding(), back: () => void closeOnboarding(), cover: 'still', root });
  return null;
}
