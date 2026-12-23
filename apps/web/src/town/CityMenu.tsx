// The city's place in the town's bar: "Town" with its menu, which arranges the city; while arranging, what is being done and Done. A
// right-click on a building opens what its office's name menu holds (RoomMenu.tsx), anywhere else in the city arranging it.
import { createContext, useContext, useState, type ReactNode } from 'react';
import { Check, ChevronDown } from 'lucide-react';
import { useRead } from '@handline/app-data';
import { Button } from '#src/ui/Button.tsx';
import { ContextMenu, Menu } from '#src/ui/Menu.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { InBar } from '#src/town/TownBar.tsx';
import { CityItem, OfficeItems } from '#src/town/RoomMenu.tsx';

/** Hears which building a right-click is on, before the menu opens. */
const MenuAt = createContext<(key: string) => void>(() => {});
export const useMenuAt = () => useContext(MenuAt);

/** The city with its right-click menu: `menu` is what it opens, given the building right-clicked or null for anywhere else. None on a
 *  phone, which only looks. */
export function CityMenuArea({ menu, children }: { menu?: (key: string | null) => ReactNode; children: ReactNode }) {
  const [at, setAt] = useState<string | null>(null);
  const items = menu?.(at);
  return (
    <ContextMenu items={items} disabled={!menu}>
      <div className="contents" onContextMenuCapture={() => setAt(null)}>
        <MenuAt.Provider value={setAt}>{children}</MenuAt.Provider>
      </div>
    </ContextMenu>
  );
}

export function CityBar({ arranging, onArrange, onDone }: { arranging: boolean; onArrange: () => void; onDone: () => void }) {
  // A phone only looks at the city: arranging it takes a pointer and room.
  const narrow = useNarrow();
  if (arranging)
    return (
      <>
        <InBar side="left">
          <span className="px-1 font-medium">Town</span>
          <span className="text-muted">Arrange city</span>
        </InBar>
        <InBar side="right">
          <Button variant="primary" icon={<Check />} onClick={onDone}>
            Done
          </Button>
        </InBar>
      </>
    );
  return (
    <InBar side="left">
      {narrow ? (
        <span className="px-1 font-medium">Town</span>
      ) : (
        <Menu
          trigger={
            <button type="button" className="flex items-center gap-1 rounded-md px-1 font-medium hover:bg-hover">
              Town
              <ChevronDown size={14} className="shrink-0 text-muted" />
            </button>
          }
        >
          <CityItem onClick={onArrange} />
        </Menu>
      )}
    </InBar>
  );
}

type Items = { onOpen: (team: string) => void; onArrangeOffice: (team: string) => void; onArrangeCity: () => void };

/** What a right-click in the city offers: on one of this board's buildings `team`, its office's actions; anywhere else, arranging the
 *  city. */
export function CityItems({ team, ...items }: { team: string | null } & Items) {
  if (team === null) return <CityItem onClick={items.onArrangeCity} />;
  return <BuildingItems team={team} {...items} />;
}

function BuildingItems({ team, onOpen, onArrangeOffice, onArrangeCity }: { team: string } & Items) {
  // Arrange office is offered as in its name menu: to one the office's rules let arrange it, once it has a layout.
  const office = useRead('office.get', { workspace: team }).data;
  const may = office?.may.arrange && office.layout;
  const arrange = may ? () => onArrangeOffice(team) : undefined;
  return <OfficeItems team={team} onOpen={() => onOpen(team)} onArrange={arrange} onArrangeCity={onArrangeCity} />;
}
