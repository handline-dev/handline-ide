// Town's one door (src/town/README.md): the rest of the app imports nothing else from src/town. It holds Town mode, whose town loads as
// its own chunk on first use, and the light pieces other screens draw: an agent's face, the look editor and the help page's marks.
// The re-exports come first and reach no screen, so a screen in an import cycle through here still finds them set.
export { Face } from '#src/town/face.tsx';
export { lookKey, lookOf, looksOf } from '@handline/app-core/look';
export { MAIL_BUBBLE } from '#src/town/sheet.ts';
export { SWATCH } from '#src/town/palette.ts';
export { editLook } from '#src/town/LookEditor.tsx';
export { PieceMenuItems } from '#src/town/pieceContext.ts';
export { useLook, useSetLook } from '#src/town/look.ts';
export { seekInTown } from '#src/town/whereabouts.ts';
export { DESK_TITLE, isDeskPreview } from '#src/town/deskTab.ts';
// The town's tabs count as laid out from the start, Town shown or not (persist/tabState sweeps what no layout has).
import '#src/town/placesKept.ts';
import type { Proposal } from '@handline/client';
import { lazy } from 'react';
import { useInTown } from '#src/layout/appMode.ts';
import { BarArrows, BarFrame } from '#src/town/barShape.tsx';
import { StillLoading } from '#src/town/StillLoading.tsx';
import { Boundary, brokenView } from '#src/ui/Boundary.tsx';
import { useLayer } from '#src/ui/layers.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

// Town mode (layout/appMode.ts): the town over the whole app in place of the sidebar and the tabs, the bottom bar staying; its own bar
// (TownBar.tsx) is then the window's strip.
const TownTab = lazy(() => import('#src/town/Town.tsx').then((m) => ({ default: m.TownTab })));

/** What hangs on an office's board, in a tab (layout/TabBody.tsx). */
export const HungTab = lazy(() => import('#src/town/HungTab.tsx').then((m) => ({ default: m.HungTab })));

const Row = lazy(() => import('#src/town/DeskRow.tsx').then((m) => ({ default: m.DeskRow })));

/** The row over the founder's desk's page, where it stands in a tab bar (Workspace.tsx). */
export function DeskRow() {
  return (
    <Boundary loading={null} failed={() => null}>
      <Row />
    </Boundary>
  );
}

const Still = lazy(() => import('#src/town/PlaceStill.tsx').then((m) => ({ default: m.PlaceStill })));

/** Where what an agent asks to hang will hang, drawn on the card that asks: nothing with no place for it, or when it cannot be drawn. */
export function PlaceStill({ hang, large, onToggle }: { hang: NonNullable<Proposal['hang']>; large: boolean; onToggle: () => void }) {
  if (!hang.place) return null;
  return (
    <Boundary loading={<StillLoading large={large} />} failed={() => null}>
      <Still hang={hang} large={large} onToggle={onToggle} />
    </Boundary>
  );
}

export function TownMode() {
  return useInTown() ? <Full /> : null;
}

function Full() {
  // A mode, not a thing to close: it only covers, and the keys go to what is open in it.
  useLayer({ cover: 'drag' });
  return (
    // Under the menus and dialogs (z-50); its layer mark tells what is drawn in Town from the IDE under it.
    <div data-layer-z={40} className="absolute inset-0 z-40 flex flex-col bg-bg">
      <Boundary loading={<Opening />} failed={brokenView('Town')}>
        <TownTab />
      </Boundary>
    </div>
  );
}

/** While Town's chunk loads on the first switch: a turning mark, not a blank page. */
function Opening() {
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {/* The bar as the town draws it, so it does not appear when the town does. */}
      <BarFrame>
        <BarArrows back={{ can: false, go: () => {} }} forward={{ can: false, go: () => {} }} />
      </BarFrame>
      <div className="flex flex-1 items-center justify-center text-muted">
        <Spinner size={24} label="Opening Town" />
      </div>
    </div>
  );
}
