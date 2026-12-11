// A simulator's own buttons in the screen tab's row: Back (Android only), Home, Rotate. A press takes the screen first, like a press in it.
import { useScreenPress } from '@handline/app-data';
import type { ScreenInput } from '@handline/client';
import { ArrowLeft, House, RotateCwSquare } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { useAction } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';

export function SimButtons({
  agent,
  platform,
  holds,
  take,
}: {
  agent: string;
  platform: string | null;
  holds: boolean;
  take: () => Promise<unknown>;
}) {
  const send = useScreenPress(agent, 'sim');
  const [turned, setTurned] = useState(false);
  const press = async (event: ScreenInput) => {
    if (!holds) await take();
    await send(event);
  };
  return (
    <span className="flex shrink-0 items-center gap-1">
      {platform === 'android' && (
        <Press label="Back" icon={<ArrowLeft size={14} aria-hidden />} run={() => press({ kind: 'button', name: 'back' })} />
      )}
      <Press label="Home" icon={<House size={14} aria-hidden />} run={() => press({ kind: 'button', name: 'home' })} />
      <Press
        label="Rotate"
        icon={<RotateCwSquare size={14} aria-hidden />}
        run={async () => {
          await press({ kind: 'rotate', to: turned ? 'portrait' : 'left' });
          setTurned(!turned);
        }}
      />
    </span>
  );
}

function Press({ label, icon, run }: { label: string; icon: ReactNode; run: () => Promise<unknown> }) {
  const { busy, go } = useAction();
  return (
    <IconButton label={label} busy={busy} onClick={() => void go(run)}>
      {icon}
    </IconButton>
  );
}
