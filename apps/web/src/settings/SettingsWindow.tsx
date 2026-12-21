// Settings as a tab, in a town window with the town in view behind it: its × or Escape closes it, where the overlay has Back to app.
import { useContext, useEffect } from 'react';
import { useCluster } from '#src/connection/clusters.tsx';
import { PaneFocused, TabClose } from '#src/layout/openTab.tsx';
import { SettingsFrame } from '#src/settings/SettingsFrame.tsx';
import { settingsWindowTaken, useSettingsWindowAim } from '#src/settings/open.ts';
import { useLayer } from '#src/ui/layers.tsx';

export function SettingsWindow() {
  const close = useContext(TabClose);
  useLayer({ close, on: useContext(PaneFocused) });
  const cluster = useCluster();
  const aim = useSettingsWindowAim(cluster);
  useEffect(() => {
    if (Object.keys(aim.to).length) settingsWindowTaken(cluster);
  }, [aim, cluster]);
  return <SettingsFrame to={aim.to} opening={aim.n} inWindow />;
}
