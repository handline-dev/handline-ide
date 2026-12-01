// Town mode (layout/appMode.ts): the town over the whole app in place of the sidebar and the tabs, the bottom bar staying; its own bar
// (TownBar.tsx) is then the window's strip. Setup not finished shows its card in the corner.
import { useInTown } from '#src/layout/appMode.ts';
import { useWindowLayer } from '#src/layout/windowLayer.tsx';
import { SetupCard } from '#src/onboarding/SetupCard.tsx';
import { TownTab } from '#src/town/Town.tsx';

export function TownMode() {
  return useInTown() ? <Full /> : null;
}

function Full() {
  useWindowLayer(true, { drag: true });
  return (
    <div className="fixed inset-x-0 top-0 bottom-7 z-40 flex flex-col bg-bg">
      <TownTab />
      <div className="absolute bottom-3 left-3 z-30 w-60 empty:hidden">
        <SetupCard />
      </div>
    </div>
  );
}
