// Town's one door (src/town/README.md): the rest of the app imports nothing else from src/town. It holds Town mode, whose town loads as
// its own chunk on first use, and the light pieces other screens draw: an agent's face and the help page's marks.
// The re-exports come first: they are leaves, so a screen in an import cycle through here still finds them set.
export { Face } from '#src/town/face.tsx';
export { figureRows, MAIL_BUBBLE } from '#src/town/sheet.ts';
export { SWATCH } from '#src/town/palette.ts';
// Town's place in the browser's history keeps step from the start, Town shown or not: a reload's entry forgets it, Back finds it.
import '#src/town/history.ts';
import { lazy } from 'react';
import { useInTown } from '#src/layout/appMode.ts';
import { Boundary, brokenView } from '#src/ui/Boundary.tsx';
import { useWindowLayer } from '#src/layout/windowLayer.tsx';
import { SetupCard } from '#src/onboarding/SetupCard.tsx';

// Town mode (layout/appMode.ts): the town over the whole app in place of the sidebar and the tabs, the bottom bar staying; its own bar
// (TownBar.tsx) is then the window's strip. Setup not finished shows its card in the corner.
const TownTab = lazy(() => import('#src/town/Town.tsx').then((m) => ({ default: m.TownTab })));

export function TownMode() {
  return useInTown() ? <Full /> : null;
}

function Full() {
  useWindowLayer({ drag: true });
  return (
    <div className="fixed inset-x-0 top-0 bottom-7 z-40 flex flex-col bg-bg">
      <Boundary loading={null} failed={brokenView('Town')}>
        <TownTab />
      </Boundary>
      <div className="absolute bottom-3 left-3 z-30 w-60 empty:hidden">
        <SetupCard />
      </div>
    </div>
  );
}
