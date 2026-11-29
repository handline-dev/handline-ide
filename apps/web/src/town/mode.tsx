// The town in full screen: over the whole app in place of the sidebar and the tabs (the status row stays, as under Settings), turned on
// and off from the town's own bar (TownBar.tsx), whose strip then moves the window.
import { useWindowLayer } from '#src/layout/windowLayer.tsx';
import { useTownFull } from '#src/town/history.ts';
import { TownTab } from '#src/town/Town.tsx';

export function TownMode() {
  return useTownFull() ? <Full /> : null;
}

function Full() {
  useWindowLayer(true, { drag: true });
  return (
    <div className="fixed inset-x-0 top-0 bottom-7 z-40 flex flex-col bg-bg">
      <TownTab full />
    </div>
  );
}
