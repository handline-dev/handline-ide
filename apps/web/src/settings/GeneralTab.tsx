// Settings > General: this app's version and updates, and the undo time.
import { Block, Setting } from '#src/settings/Meter.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { UpdatesBlock } from '#src/settings/UpdatesBlock.tsx';
import { undoSeconds } from '#src/ui/held.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { NumberStepper } from '#src/ui/NumberStepper.tsx';

export function GeneralTab() {
  const undo = undoSeconds.useValue();
  const setOne = useSetOne();
  const setUndo = (n: number) => {
    const was = undoSeconds.get();
    undoSeconds.set(n);
    setOne.setAsync('undo_s', n).catch(() => undoSeconds.set(was));
  };
  return (
    <SettingsPage keep="settings-general" title="General" note="This app.">
      <UpdatesBlock />
      <Block title="Undo">
        <Setting title="Seconds to undo">
          <NumberStepper label="Seconds to undo" value={undo} max={30} zeroWord="Off" onCommit={setUndo} />
        </Setting>
      </Block>
    </SettingsPage>
  );
}
