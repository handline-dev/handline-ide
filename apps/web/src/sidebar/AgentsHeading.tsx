// The heading over the agent list: the unread view's button, and a menu that folds or unfolds every workspace at once. A workspace's
// own heading keeps its New agent (+) on hover.
import { useDirectory, useNav } from '@handline/app-data';
import { ChevronsDownUp, ChevronsUpDown, Ellipsis } from 'lucide-react';
import { UnreadButton } from '#src/sidebar/Unread.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';

export function AgentsHeading() {
  const { nav, change } = useNav();
  const all = useDirectory().workspaces.map((w) => w.key);
  return (
    <div className="flex h-7 items-center gap-1 pl-2 text-xs font-medium text-muted">
      <span className="flex-1">Agents</span>
      <UnreadButton />
      <Menu
        align="end"
        trigger={
          <IconButton label="Agent list options">
            <Ellipsis size={14} />
          </IconButton>
        }
      >
        <MenuItem icon={<ChevronsDownUp size={14} />} disabled={!all.length} onClick={() => change({ folded: all })}>
          Collapse all
        </MenuItem>
        <MenuItem icon={<ChevronsUpDown size={14} />} disabled={!nav.folded.length} onClick={() => change({ folded: [] })}>
          Expand all
        </MenuItem>
      </Menu>
    </div>
  );
}
