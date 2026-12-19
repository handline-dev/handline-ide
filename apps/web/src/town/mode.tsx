// Town's one door (src/town/README.md): the rest of the app imports nothing else from src/town. It holds Town mode, whose town loads as
// its own chunk on first use, and the light pieces other screens draw: an agent's face, the look editor and the help page's marks.
// The re-exports come first and reach no screen, so a screen in an import cycle through here still finds them set.
export { Face } from '#src/town/face.tsx';
export { lookKey, lookOf, looksOf } from '@handline/app-core/look';
export { MAIL_BUBBLE } from '#src/town/sheet.ts';
export { SWATCH } from '#src/town/palette.ts';
export { editLook } from '#src/town/LookEditor.tsx';
export { seekInTown } from '#src/town/whereabouts.ts';
// Town's place in the browser's history keeps step from the start, Town shown or not: a reload's entry forgets it, Back finds it.
import '#src/town/history.ts';
// The town's tabs count as laid out from the start, Town shown or not (persist/tabState sweeps what no layout has).
import '#src/town/placesKept.ts';
import { lazy } from 'react';
import { useInTown } from '#src/layout/appMode.ts';
import { Boundary, brokenView } from '#src/ui/Boundary.tsx';
import { useLayer } from '#src/ui/layers.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

// Town mode (layout/appMode.ts): the town over the whole app in place of the sidebar and the tabs, the bottom bar staying; its own bar
// (TownBar.tsx) is then the window's strip.
const TownTab = lazy(() => import('#src/town/Town.tsx').then((m) => ({ default: m.TownTab })));

export function TownMode() {
  return useInTown() ? <Full /> : null;
}

function Full() {
  // A mode, not a thing to close: it only covers, and the keys go to what is open in it.
  useLayer({ cover: 'drag' });
  return (
    // A web page laid over a slot in Town comes just over this layer (tools/webPages.tsx), still under the menus and dialogs (z-50).
    <div data-layer-z={40} className="fixed inset-x-0 top-0 bottom-7 z-40 flex flex-col bg-bg">
      <Boundary loading={<Opening />} failed={brokenView('Town')}>
        <TownTab />
      </Boundary>
    </div>
  );
}

/** While Town's chunk loads on the first switch: a turning mark, not a blank page. */
function Opening() {
  return (
    <div className="flex flex-1 items-center justify-center text-muted">
      <Spinner size={24} label="Opening Town" />
    </div>
  );
}
