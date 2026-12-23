// Settings > People, the person rows: each person with their @handle, where they are now, role, devices and what waits between you, and the invite links still open.
import { Check, ChevronRight, Copy, Ellipsis, Link2, Trash2, X } from 'lucide-react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import { confirm } from '#src/ui/modal.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { useCopy } from '#src/ui/copy.ts';
import { PersonFace, YouBadge } from '#src/settings/PersonFace.tsx';
import { PersonPlace, RowWaits } from '#src/settings/PersonWaits.tsx';
import { useNow } from '@handline/app-react';
import { clockTime, day } from '@handline/app-core/shared';
import { useClusterName } from '#src/connection/clusters.tsx';
import type { usePeopleWrites } from '#src/settings/data/people.ts';
import { inviteState, type PersonRow } from '#src/settings/data/people.ts';
import type { Person } from '@handline/client';

const ROW = 'flex items-center gap-3 border-b border-border py-2.5 text-sm';
const NAME = 'flex min-w-0 flex-1 items-center gap-2';
// A narrow window keeps the names: the devices and the handles go, then the role.
const ROLE_COL = 'hidden w-24 shrink-0 @lg:block';
const INFO_COL = 'hidden w-28 shrink-0 text-muted @2xl:block';
const HANDLE = 'hidden truncate text-muted @2xl:inline';
const ACTIONS = 'flex w-56 shrink-0 items-center justify-end gap-1';
const ROLE = { owner: 'Owner', member: 'Member' } as const;

const made = (iso: string, now: number) =>
  new Date(iso).toDateString() === new Date(now).toDateString() ? `made today ${clockTime(iso)}` : `made ${day(iso)}`;
const devicesWord = (n: number) => (n === 1 ? '1 device' : `${n} devices`);
const macsWord = (n: number) => (n === 1 ? 'Their 1 Mac leaves' : n ? `Their ${n} Macs leave` : 'Their Macs leave');

/** `open`/`toggle`: an owner opens a person's row to their accounts (not their own: those are under You). */
export function PersonLine({
  p,
  owner,
  w,
  open = false,
  toggle,
}: {
  p: PersonRow;
  owner: boolean;
  w: ReturnType<typeof usePeopleWrites>;
  open?: boolean;
  toggle?: () => void;
}) {
  const other: Person['role'] = p.role === 'owner' ? 'member' : 'owner';
  const cluster = useClusterName()?.name || 'the cluster';
  const keep = useKeepPlace(open);
  const askRemove = () =>
    void confirm({
      title: `Remove ${p.display_name}?`,
      message: (
        <ul className="list-disc pl-5">
          <li>
            {macsWord(p.devices)} {cluster}
          </li>
          <li>{'Their AI accounts are logged out and removed' /* copy-ok: what person.remove does, in the approved design's words */}</li>
          <li>Agents and tasks stay</li>
        </ul>
      ),
      confirmText: 'Remove',
      danger: true,
      icon: <Trash2 />,
      run: () => w.remove(p.key),
    });
  return (
    <li className={ROW}>
      <span className={NAME}>
        {toggle ? (
          <button
            type="button"
            {...keep}
            aria-expanded={open}
            aria-label={`${open ? 'Close' : 'Open'} ${p.display_name}`}
            onClick={toggle}
            className="shrink-0 text-muted"
          >
            <ChevronRight size={14} className={open ? 'rotate-90' : ''} />
          </button>
        ) : (
          <span className="w-3.5 shrink-0" />
        )}
        <PersonFace name={p.display_name} you={p.you} here={p.here} />
        <span className="truncate font-medium">{p.display_name}</span>
        {p.handle && <span className={HANDLE}>@{p.handle}</span>}
        {p.you && <YouBadge />}
        <PersonPlace p={p} />
      </span>
      <span className={ROLE_COL}>{ROLE[p.role]}</span>
      <span className={INFO_COL}>{devicesWord(p.devices)}</span>
      <span className={ACTIONS}>
        <RowWaits p={p} />
        {owner && !p.you ? (
          <Menu
            align="end"
            trigger={
              <IconButton label={`More for ${p.display_name}`}>
                <Ellipsis size={16} />
              </IconButton>
            }
          >
            <MenuItem onClick={() => void w.setRole(p.key, other)}>{other === 'owner' ? 'Make owner' : 'Make member'}</MenuItem>
            <MenuSeparator />
            <MenuItem onClick={askRemove}>Remove</MenuItem>
          </Menu>
        ) : (
          <span className="size-7" />
        )}
      </span>
    </li>
  );
}

export function InviteLine({ p, owner, w }: { p: Person; owner: boolean; w: ReturnType<typeof usePeopleWrites> }) {
  const now = useNow();
  const accepted = p.join_state === 'accepted';
  const { link, left: expiry } = inviteState(p, now);
  const left = accepted ? 'Accepted' : expiry;
  const { copied, copy } = useCopy();
  const cancel = useAction();
  return (
    <li className={ROW}>
      <span className={NAME}>
        <span className="grid size-7 shrink-0 place-items-center rounded-full border border-border text-muted">
          <Link2 size={14} />
        </span>
        <span className="shrink-0">{accepted ? p.display_name || p.account?.email || 'Invite' : 'Invite link'}</span>
        {!accepted && p.invited_at && <span className={HANDLE}>{made(p.invited_at, now)}</span>}
        <span className="truncate text-muted @2xl:hidden">{left}</span>
      </span>
      <span className={ROLE_COL}>{ROLE[p.role]}</span>
      <span className={INFO_COL}>{left}</span>
      <span className={ACTIONS}>
        {!accepted && link && (
          <Button size="sm" variant="ghost" icon={copied ? <Check /> : <Copy />} onClick={() => copy(link, 'Invite link')}>
            Copy
          </Button>
        )}
        {owner && (
          <Button size="sm" variant="ghost" icon={<X />} busy={cancel.busy} onClick={() => void cancel.go(() => w.remove(p.key))}>
            Cancel
          </Button>
        )}
      </span>
    </li>
  );
}
