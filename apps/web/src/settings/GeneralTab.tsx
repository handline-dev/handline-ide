// Settings > General: this app's version and updates, the undo time, and the least size of a pane.
import { Block, Setting } from '#src/settings/Meter.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { UpdatesBlock } from '#src/settings/UpdatesBlock.tsx';
import { undoSeconds } from '#src/ui/held.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { NumberStepper } from '#src/ui/NumberStepper.tsx';
import { paneMin, setPaneMin } from '#src/layout/paneMin.ts';

export function GeneralTab() {
  const undo = undoSeconds.useValue();
  const setOne = useSetOne();
  const min = paneMin.useValue();
  const setUndo = (n: number) => {
    const was = undoSeconds.get();
    undoSeconds.set(n);
    setOne.setAsync('undo_s', n).catch(() => undoSeconds.set(was));
  };
  return (
    <SettingsPage keep="settings-general" title="General">
      <UpdatesBlock />
      <Block title="Undo">
        <Setting title="Seconds to undo">
          <NumberStepper label="Seconds to undo" value={undo} max={30} zeroWord="Off" onCommit={setUndo} />
        </Setting>
      </Block>
      <Block title="Panes">
        <Setting title="Minimum width">
          <NumberStepper
            label="Minimum pane width"
            value={min.w}
            max={2000}
            zeroWord="Off"
            onCommit={(w) => setPaneMin({ ...paneMin.get(), w })}
          />
        </Setting>
        <Setting title="Minimum height">
          <NumberStepper
            label="Minimum pane height"
            value={min.h}
            max={2000}
            zeroWord="Off"
            onCommit={(h) => setPaneMin({ ...paneMin.get(), h })}
          />
        </Setting>
      </Block>
    </SettingsPage>
  );
}
