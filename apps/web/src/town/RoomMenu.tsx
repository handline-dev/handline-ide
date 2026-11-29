// An office's menu, from its name in the town's bar: the team's name (Enter renames it, workspace.set; a name the daemon refuses says
// why in a toast), the office's layout, Compact or Roomy, kept per office in this browser, and for a roomy one another arrangement.
import { useWrite, why } from '@handline/app-data';
import { ChevronDown, Dices } from 'lucide-react';
import { useState } from 'react';
import { workspaceNameOf } from '#src/onboarding/firstTask.ts';
import { usePersisted } from '#src/persist/kv.ts';
import type { Density } from '#src/town/fit.ts';
import { Button } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';
import { toast } from '#src/ui/toast.tsx';

const DENSITIES = ['compact', 'roomy'] as const;
const WORD: Record<Density, string> = { compact: 'Compact', roomy: 'Roomy' };

/** An office's layout, kept per office. */
export const useDensity = (team: string) =>
  usePersisted<Density>(`town/density/${team}`, 'roomy', (d) => (DENSITIES.includes(d) ? d : 'roomy'));

/** `fixed`: the HQ, whose name and layout are its own: its name alone, no menu. */
export function RoomMenu(props: {
  team: string;
  name: string;
  fixed?: boolean;
  density: Density;
  onDensity: (d: Density) => void;
  onReroll: () => void;
}) {
  const { name, fixed } = props;
  if (fixed) return <span className="truncate font-medium">{name}</span>;
  return (
    <Popover
      trigger={
        <button type="button" className="flex min-w-0 items-center gap-1 rounded-md px-1 font-medium hover:bg-hover">
          <span className="truncate">{name}</span>
          <ChevronDown size={14} className="shrink-0 text-muted" />
        </button>
      }
    >
      <Room {...props} />
    </Popover>
  );
}

function Room({ team, name, density, onDensity, onReroll }: Parameters<typeof RoomMenu>[0]) {
  const set = useWrite('workspace.set');
  const [typed, setTyped] = useState(name);
  const rename = () => {
    const next = workspaceNameOf(typed);
    // Nothing a name can be made of (no Latin letter) keeps the name it has.
    if (!/[a-z]/i.test(typed) || next === name) return setTyped(name);
    set.mutate({ workspace: team, name: next }, { onError: (e) => toast(why(e), { tone: 'warning' }) });
  };
  return (
    <div className="flex w-60 flex-col gap-3">
      <Field label="Name">
        <Input
          value={typed}
          onChange={(e) => setTyped(e.target.value)}
          onBlur={rename}
          onKeyDown={(e) => {
            e.stopPropagation();
            if (e.key === 'Enter' && !e.nativeEvent.isComposing) rename();
          }}
        />
      </Field>
      <Segmented label="Layout" value={density} options={DENSITIES} word={(d) => WORD[d]} onChange={onDensity} />
      {density === 'roomy' && (
        <Button variant="soft" onClick={onReroll}>
          <Dices size={14} />
          Another layout
        </Button>
      )}
    </div>
  );
}
