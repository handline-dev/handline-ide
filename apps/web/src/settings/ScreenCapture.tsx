// Screen capture for one agent (its settings page): its own block, which is on while the shared one (Agent defaults) is.
import { useSetOne } from '#src/settings/data/setOne.ts';
import { useSettings, why } from '@handline/app-data';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

const BLOCK = 'Block screen capture';
const NAMES = 'The refusal names this setting.';

type Values = { block_screen_capture?: boolean; screencapture_via_handline?: boolean };

/** One agent's settings: its own block; while every agent's is on, it shows on and says so. Off writes null, back to the shared one. */
export function ScreenCaptureAgent({ agent }: { agent: string }) {
  const settings = useSettings(agent).data;
  const save = useSetOne();
  if (!settings) return null;
  const shared = (settings.values as Values).block_screen_capture === true;
  const own = (settings.overrides as Values | undefined)?.block_screen_capture === true;
  return (
    <Block title="Screen capture">
      <Setting title={BLOCK} note={shared ? 'On for every agent in Settings > Agents.' : `Its window capture is refused. ${NAMES}`}>
        <Toggle
          label={BLOCK}
          on={shared || own}
          disabled={shared || save.isPending}
          onChange={(on) => save.set('block_screen_capture', on ? true : null, { agent })}
        />
      </Setting>
      {!!save.error && (
        <p className="text-xs text-danger" role="alert">
          {why(save.error)}
        </p>
      )}
    </Block>
  );
}
