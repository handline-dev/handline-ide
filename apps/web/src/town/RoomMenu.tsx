// An office's menu, from its name in the town's bar: the team's name (Enter renames it, workspace.set; a name the daemon refuses says
// why in a toast), the office's layout, Compact or Roomy, kept per office in this browser, and for a roomy one another arrangement.
import { useWrite } from '@handline/app-data';
import { ChevronDown, Dices, DoorOpen, LayoutGrid, Move } from 'lucide-react';
import { useState, type KeyboardEvent } from 'react';
import { workspaceNameOf } from '#src/onboarding/firstTask.ts';
import { usePersisted } from '#src/persist/kv.ts';
import { DENSITIES, WORD, type Density } from '#src/town/fit.ts';
import type { Visits } from '#src/town/Visit.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { NamePicker } from '#src/ui/NamePicker.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { useNarrow } from '#src/ui/narrow.ts';

/** An office's layout, kept per office. */
export const useDensity = (team: string) =>
  usePersisted<Density>(`town/density/${team}`, 'wide', (d) => (DENSITIES.includes(d) ? d : 'wide'));

/** `fixed`: the HQ, whose name and layout are its own, or an office being visited: its name alone, no menu. */
export function RoomMenu(props: {
  team: string;
  name: string;
  fixed?: boolean;
  density: Density;
  /** Arranged by hand: drawn as arranged, whatever the layout picked. */
  arranged?: boolean;
  onDensity: (d: Density) => void;
  /** Opens the layouts to pick from (LayoutPick.tsx). */
  onPick: () => void;
  onReroll: () => void;
  /** Starts arranging the office, for one the office's rules let arrange it. */
  onArrange?: () => void;
  visits?: Visits;
}) {
  const { name, fixed, onArrange } = props;
  const [open, setOpen] = useState(false);
  // A phone only looks at an office: arranging one takes a pointer and room.
  const narrow = useNarrow();
  if (fixed) return <span className="truncate font-medium">{name}</span>;
  const arrange =
    onArrange && !narrow
      ? () => {
          setOpen(false);
          onArrange();
        }
      : undefined;
  return (
    <Popover
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button type="button" className="flex min-w-0 items-center gap-1 rounded-md px-1 font-medium hover:bg-hover">
          <span className="truncate">{name}</span>
          <ChevronDown size={14} className="shrink-0 text-muted" />
        </button>
      }
    >
      <Room {...props} onArrange={arrange} />
    </Popover>
  );
}

/** How many offices to visit are listed before one is searched for. */
const LISTED = 8;

function Room({ team, name, density, arranged, onPick, onReroll, onArrange, visits }: Parameters<typeof RoomMenu>[0]) {
  const set = useWrite('workspace.set');
  const [typed, setTyped] = useState(name);
  const officeOf = (key: string) => visits?.offices.find((o) => o.key === key);
  const rename = () => {
    const next = workspaceNameOf(typed);
    // Nothing a name can be made of (no Latin letter) keeps the name it has.
    if (!/[a-z]/i.test(typed) || next === name) return setTyped(name);
    set.mutate({ workspace: team, name: next });
  };
  const renameOnEnter = (e: KeyboardEvent<HTMLInputElement>) => {
    e.stopPropagation();
    if (e.key === 'Enter' && !e.nativeEvent.isComposing) rename();
  };
  return (
    <div className="flex w-60 flex-col gap-3">
      <Field label="Name">
        <Input value={typed} onChange={(e) => setTyped(e.target.value)} onBlur={rename} onKeyDown={renameOnEnter} />
      </Field>
      {!arranged && (
        <Button variant="soft" onClick={onPick}>
          <LayoutGrid size={14} />
          Layout: {WORD[density]}
        </Button>
      )}
      {!arranged && density === 'roomy' && (
        <Button variant="soft" onClick={onReroll}>
          <Dices size={14} />
          Another layout
        </Button>
      )}
      {onArrange && (
        <Button variant="soft" icon={<Move />} onClick={onArrange}>
          Arrange office
        </Button>
      )}
      {visits && visits.offices.length > 0 && (
        <NamePicker
          trigger={
            <Button variant="soft" icon={<DoorOpen />}>
              Visit another office
            </Button>
          }
          everyone={visits.offices.map((o) => o.key)}
          likely={visits.offices.slice(0, LISTED).map((o) => o.key)}
          label={(key) => officeOf(key)?.name ?? key}
          note={(key) => officeOf(key)?.place}
          placeholder="Find an office"
          onPick={visits.go}
        />
      )}
    </div>
  );
}
