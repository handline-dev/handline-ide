// An office's menu, from its name in the town's bar: the offices, each with its agents, the one shown checked and another gone to when
// picked; then arranging the office (Arrange.tsx), its history (OfficeHistory.tsx), its name and its Settings, in a town window.
import { Building2, ChevronDown, History, Pencil, Settings, Sofa } from 'lucide-react';
import { useCluster } from '#src/connection/clusters.tsx';
import { usePersisted } from '#src/persist/kv.ts';
import { aimSettingsWindow } from '#src/settings/open.ts';
import { DENSITIES, type Density } from '#src/town/fit.ts';
import { Menu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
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

/** `fixed`: the HQ, whose name is its own: its name alone, no menu. */
export function RoomMenu({
  team,
  name,
  fixed,
  offices,
  onArrange,
  onHistory,
}: {
  team: string;
  name: string;
  fixed?: boolean;
  offices?: Offices;
  /** Opens the Arrange panel, for one the office's rules let arrange it. */
  onArrange?: () => void;
  /** Opens the office's history. */
  onHistory?: () => void;
}) {
  // A phone only looks at an office: arranging one takes a pointer and room.
  const narrow = useNarrow();
  const { rename } = useWorkspaceActions(team);
  const { show } = useTownShown();
  const cluster = useCluster();
  const settings = () => {
    aimSettingsWindow(cluster, { section: 'workspace', workspace: team });
    show('preferences', 'Settings');
  };
  if (fixed) return <span className="truncate font-medium">{name}</span>;
  const arrange = narrow ? undefined : onArrange;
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
        // However many offices there are, the menu keeps to the window and its actions stay in reach.
        <div className="max-h-72 overflow-y-auto">
          {list.map((o) => {
            const here = o.key === offices?.here;
            return (
              <MenuItem
                key={o.key}
                icon={<Building2 size={14} />}
                checked={here}
                end={here ? undefined : String(o.people)}
                onClick={here ? undefined : () => offices?.go(o.key)}
              >
                {o.name}
                {o.place && <span className="pl-1.5 text-muted">{o.place}</span>}
              </MenuItem>
            );
          })}
        </div>
      )}
      {list.length > 0 && <MenuSeparator />}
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
    </Menu>
  );
}
