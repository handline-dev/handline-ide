// An office's menu, from its name in the town's bar: the offices, each with its agents, the one shown checked and another gone to when
// picked; then arranging the office (Arrange.tsx), its history (OfficeHistory.tsx), its name and its Settings, in a town window. The same
// actions open on a right-click of its floor, and of its building, where arranging the city follows them (OfficeItems).
import { Building2, ChevronDown, DoorOpen, History, Move, Pencil, Pin, Settings, Sofa } from 'lucide-react';
import type { ReactNode } from 'react';
import { useCluster } from '#src/connection/clusters.tsx';
import { usePersisted } from '#src/persist/kv.ts';
import { aimSettingsWindow } from '#src/settings/open.ts';
import { DENSITIES, type Density } from '#src/town/fit.ts';
import { Menu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { useTownShown } from '#src/town/Windows.tsx';
import { useWorkspaceActions } from '#src/workspace/WorkspaceMenu.tsx';

/** An office's layout, kept per office. */
export const useDensity = (team: string) =>
  usePersisted<Density>(`town/density/${team}`, 'wide', (d) => (DENSITIES.includes(d) ? d : 'wide'));

/** The offices one can go to from an office: each with how many agents it has. */
export type Offices = {
  list: readonly { key: string; name: string; place?: string; people: number }[];
  /** The office shown. */
  here: string;
  go: (key: string) => void;
};

/** What can be done to an office, each left out where it is not given. Arranging takes a pointer and room, so a phone has none. */
export type OfficeActions = {
  /** Goes into it, from the city. */
  onOpen?: () => void;
  /** Hangs a site, a picture or a file in it, for one the office's rules let hang. */
  onHang?: () => void;
  /** Arranges it, for one the office's rules let arrange it. */
  onArrange?: () => void;
  /** Opens its history. */
  onHistory?: () => void;
  /** Arranges the city's buildings. */
  onArrangeCity?: () => void;
};

/** An office's actions, as items of a menu: its name menu's, and its building's and floor's right-click; `more` follows Open office. */
export function OfficeItems({
  team,
  onOpen,
  more,
  onHang,
  onArrange,
  onHistory,
  onArrangeCity,
}: { team: string; more?: ReactNode } & OfficeActions) {
  const narrow = useNarrow();
  const { rename } = useWorkspaceActions(team);
  const { show } = useTownShown();
  const cluster = useCluster();
  const settings = () => {
    aimSettingsWindow(cluster, { section: 'workspace', workspace: team });
    show('preferences', 'Settings');
  };
  const hang = narrow ? undefined : onHang;
  const arrange = narrow ? undefined : onArrange;
  const city = narrow ? undefined : onArrangeCity;
  return (
    <>
      {onOpen && (
        <>
          <MenuItem icon={<DoorOpen size={14} />} onClick={onOpen}>
            Open office
          </MenuItem>
          {more}
          <MenuSeparator />
        </>
      )}
      {hang && (
        <MenuItem icon={<Pin size={14} />} onClick={hang}>
          Hang here…
        </MenuItem>
      )}
      {arrange && (
        <MenuItem icon={<Sofa size={14} />} onClick={arrange}>
          Arrange office
        </MenuItem>
      )}
      {onHistory && (
        <MenuItem icon={<History size={14} />} onClick={onHistory}>
          History
        </MenuItem>
      )}
      <MenuItem icon={<Pencil size={14} />} onClick={rename}>
        Rename…
      </MenuItem>
      <MenuItem icon={<Settings size={14} />} onClick={settings}>
        Settings…
      </MenuItem>
      {city && <MenuSeparator />}
      {city && <CityItem onClick={city} />}
    </>
  );
}

/** Arranging the city's buildings. */
export const CityItem = ({ onClick }: { onClick: () => void }) => (
  <MenuItem icon={<Move size={14} />} onClick={onClick}>
    Arrange city
  </MenuItem>
);

/** `fixed`: the HQ, whose name is its own: its name alone, no menu. */
export function RoomMenu({
  team,
  name,
  fixed,
  offices,
  ...actions
}: {
  team: string;
  name: string;
  fixed?: boolean;
  offices?: Offices;
} & OfficeActions) {
  if (fixed) return <span className="truncate font-medium">{name}</span>;
  const list = offices?.list ?? [];
  return (
    <Menu
      trigger={
        <button type="button" className="flex min-w-0 items-center gap-1 rounded-md px-1 font-medium hover:bg-hover">
          <span className="truncate">{name}</span>
          <ChevronDown size={14} className="shrink-0 text-muted" />
        </button>
      }
    >
      {list.length > 0 && (
        // However many offices there are, the menu keeps to the window and its actions stay in reach; it ends on half a row, fading, so
        // more below shows.
        <ScrollFade className="max-h-66">
          {list.map((o) => {
            const here = o.key === offices?.here;
            return (
              <MenuItem
                key={o.key}
                icon={<Building2 size={14} />}
                checked={here}
                end={String(o.people)}
                onClick={here ? undefined : () => offices?.go(o.key)}
              >
                {o.name}
                {o.place && <span className="pl-1.5 text-muted">{o.place}</span>}
              </MenuItem>
            );
          })}
        </ScrollFade>
      )}
      {list.length > 0 && <MenuSeparator />}
      <OfficeItems team={team} {...actions} />
    </Menu>
  );
}
