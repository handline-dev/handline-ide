// Settings > People: each person with their @handle, where they are now, role, devices and what waits between you, the invite links still open, and Add person.
import { Check, Copy, Ellipsis, Link2, Trash2, UserPlus, X } from 'lucide-react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ListLoading } from '#src/ui/Loading.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Menu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import { confirm } from '#src/ui/modal.tsx';
import { useCopy } from '#src/ui/copy.ts';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { openAddPerson } from '#src/settings/AddPerson.tsx';
import { PersonFace } from '#src/settings/PersonFace.tsx';
import { PersonPlace, RowWaits } from '#src/settings/PersonWaits.tsx';
import { OwnPersonLine } from '#src/settings/OwnPersonLine.tsx';
import { useNow } from '@handline/app-react';
import { clockTime, day } from '@handline/app-core/shared';
import { useClusterName } from '#src/connection/clusters.tsx';
import { usePeople, usePeopleWrites, inviteState, type PersonRow } from '#src/settings/data/people.ts';
import type { Person } from '@handline/client';
import { YourGithub } from '#src/usage/GithubAccount.tsx';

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

function PersonLine({ p, owner, w }: { p: PersonRow; owner: boolean; w: ReturnType<typeof usePeopleWrites> }) {
  const other: Person['role'] = p.role === 'owner' ? 'member' : 'owner';
  const cluster = useClusterName()?.name || 'the cluster';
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
  if (p.you)
    return (
      <OwnPersonLine
        p={p}
        row={ROW}
        cols={{ role: ROLE_COL, info: INFO_COL, actions: ACTIONS, handle: HANDLE }}
        role={ROLE[p.role]}
        info={devicesWord(p.devices)}
        w={w}
      />
    );
  return (
    <li className={ROW}>
      <span className={NAME}>
        <PersonFace name={p.display_name} here={p.here} />
        <span className="truncate font-medium">{p.display_name}</span>
        {p.handle && <span className={HANDLE}>@{p.handle}</span>}
        <PersonPlace p={p} />
      </span>
      <span className={ROLE_COL}>{ROLE[p.role]}</span>
      <span className={INFO_COL}>{devicesWord(p.devices)}</span>
      <span className={ACTIONS}>
        <RowWaits p={p} />
        {owner ? (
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

function InviteLine({ p, owner, w }: { p: Person; owner: boolean; w: ReturnType<typeof usePeopleWrites> }) {
  const now = useNow();
  const { link, left } = inviteState(p, now);
  const { copied, copy } = useCopy();
  const cancel = useAction();
  return (
    <li className={ROW}>
      <span className={NAME}>
        <span className="grid size-7 shrink-0 place-items-center rounded-full border border-border text-muted">
          <Link2 size={14} />
        </span>
        <span className="shrink-0">Invite link</span>
        {p.invited_at && <span className={HANDLE}>{made(p.invited_at, now)}</span>}
        <span className="truncate text-muted @2xl:hidden">{left}</span>
      </span>
      <span className={ROLE_COL}>{ROLE[p.role]}</span>
      <span className={INFO_COL}>{left}</span>
      <span className={ACTIONS}>
        {link && (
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

export function PeopleTab() {
  const { q, rows, invites, mine, owner } = usePeople();
  const w = usePeopleWrites();
  return (
    <SettingsPage
      keep="people"
      title="People"
      action={
        owner && (
          <Button variant="primary" icon={<UserPlus />} onClick={() => void openAddPerson({ named: !!mine?.handle })}>
            Add person
          </Button>
        )
      }
    >
      {q.isPending ? (
        <ListLoading rows={3} />
      ) : q.isError ? (
        <LoadFailed what="people" error={q.error} retry={() => void q.refetch()} busy={q.isFetching} />
      ) : (
        <ul className="@container border-t border-border">
          {rows.map((p) => (
            <PersonLine key={p.key} p={p} owner={owner} w={w} />
          ))}
          {invites.map((p) => (
            <InviteLine key={p.key} p={p} owner={owner} w={w} />
          ))}
        </ul>
      )}
      <YourGithub />
    </SettingsPage>
  );
}
