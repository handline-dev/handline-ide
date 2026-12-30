// The heading over the agent list: the unread view's button, and a menu that folds or unfolds every workspace at once; in the unread
// view, Mark all read instead of the menu. A workspace's own heading keeps its New agent (+) on hover.
import { unreadCount } from '@handline/app-core/shared';
import { isGroupFold, useAgents, useDirectory, useNav, useWrite } from '@handline/app-data';
import { CheckCheck, ChevronsDownUp, ChevronsUpDown, Ellipsis } from 'lucide-react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { useLost } from '#src/connection/lost.ts';
import { UnreadButton } from '#src/sidebar/Unread.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';

export function AgentsHeading() {
  const { nav, change } = useNav();
  const all = useDirectory().workspaces.map((w) => w.key);
  const unread = unreadCount(useAgents().data?.agents ?? []);
  const seen = useWrite('chat.seen_all');
  const lost = useLost();
  const reading = useAction();
  if (nav.unread_only)
    return (
      <div className="flex h-7 items-center gap-1 pl-2 text-xs font-medium text-muted">
        <span className="flex-1">Unread</span>
        <Button
          size="sm"
          variant="ghost"
          icon={<CheckCheck size={14} />}
          disabled={!unread || lost}
          busy={reading.busy}
          onClick={() => void reading.go(() => seen.mutateAsync({}))}
        >
          Mark all read
        </Button>
        <UnreadButton />
      </div>
    );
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
        <MenuItem
          icon={<ChevronsDownUp size={14} />}
          disabled={!all.length}
          onClick={() => change({ folded: [...all, ...nav.folded.filter(isGroupFold)] })}
        >
          Collapse all
        </MenuItem>
        <MenuItem icon={<ChevronsUpDown size={14} />} disabled={!nav.folded.length} onClick={() => change({ folded: [] })}>
          Expand all
        </MenuItem>
      </Menu>
    </div>
  );
}
