// Later, the same in every menu that has it: when a put-off request comes back, and Now for one that is put off.
import { laterChoices } from '@handline/app-core/requests';
import { useNow } from '@handline/app-react';
import { Clock } from 'lucide-react';
import { useLost } from '#src/connection/lost.ts';
import { MenuItem, SubMenu } from '#src/ui/Menu.tsx';

/** Now, as a time to come back at: one long past, so no clock that runs ahead holds the row. */
export const LATER_NOW = new Date(0).toISOString();

/** `onPick` takes the time it comes back; Now is offered only on what is already put off (`isOff`). */
type Picks = { isOff?: boolean; onPick: (until: string) => void };

export function LaterItems({ isOff, onPick }: Picks) {
  const now = useNow();
  const lost = useLost();
  return (
    <>
      {isOff && (
        <MenuItem disabled={lost} onClick={() => onPick(LATER_NOW)}>
          Now
        </MenuItem>
      )}
      {laterChoices(now).map((c) => (
        <MenuItem key={c.label} end={c.means} disabled={lost} onClick={() => onPick(c.until)}>
          {c.label}
        </MenuItem>
      ))}
    </>
  );
}

export function LaterMenu({ label = 'Later', ...picks }: Picks & { label?: string }) {
  return (
    <SubMenu label={label} icon={<Clock size={14} />}>
      <LaterItems {...picks} />
    </SubMenu>
  );
}
