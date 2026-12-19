// Settings as a tab, in a town window with the town in view behind it: its × or Escape closes it, where the overlay has Back to app.
import { useContext } from 'react';
import { PaneFocused, TabClose } from '#src/layout/openTab.tsx';
import { SettingsFrame } from '#src/settings/SettingsFrame.tsx';
import { useLayer } from '#src/ui/layers.tsx';

const FROM_LAST = {};

export function SettingsWindow() {
  const close = useContext(TabClose);
  useLayer({ close, on: useContext(PaneFocused) });
  return <SettingsFrame to={FROM_LAST} inWindow />;
}
