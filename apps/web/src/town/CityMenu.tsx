// The city's place in the town's bar: "Town" with its menu, which arranges the city; while arranging, what is being done and Done. A
// right-click on a building opens its menu (BuildingMenu.tsx), anywhere else in the city arranging it.
import { createContext, useContext, useState, type ReactNode } from 'react';
import { Check, ChevronDown } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';
import { ContextMenu, Menu } from '#src/ui/Menu.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { InBar } from '#src/town/TownBar.tsx';
import { CityItem } from '#src/town/RoomMenu.tsx';
import { BuildingItems, type Building } from '#src/town/BuildingMenu.tsx';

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

/** What a right-click in the city offers: on a building with a workspace page, its actions; anywhere else, arranging the city. */
export function CityItems({ building, ...items }: { building: Building | null } & Items) {
  if (!building) return <CityItem onClick={items.onArrangeCity} />;
  return <BuildingItems building={building} {...items} />;
}
