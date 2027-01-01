/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > People, the person rows: each person with their @handle, where they are now, role, devices and what waits between you, and the invite links still open.
import { Check, Copy, Link2, RotateCw, X } from 'lucide-react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { useCopy } from '#src/ui/copy.ts';
import { PersonFace, YouBadge } from '#src/settings/PersonFace.tsx';
import { PersonPlace, RowWaits } from '#src/settings/PersonWaits.tsx';
import { useNow } from '@handline/app-react';
import { clockTime, day } from '@handline/app-core/shared';
import type { usePeopleWrites } from '#src/settings/data/people.ts';
import { initials, inviteState, type PersonRow } from '#src/settings/data/people.ts';
import type { Person } from '@handline/client';

const ROW = 'flex items-center gap-3 px-4 py-2.5 text-sm';
const NAME = 'flex min-w-0 flex-1 items-center gap-2';
// A narrow window keeps the names: the devices and the handles go, then the role.
const ROLE_COL = 'hidden w-24 shrink-0 @lg:block';
const INFO_COL = 'hidden w-28 shrink-0 text-muted @2xl:block';
const HANDLE = 'hidden truncate text-muted @2xl:inline';
const ACTIONS = 'flex w-44 shrink-0 items-center justify-end gap-1';
const ROLE = { owner: 'Owner', member: 'Member' } as const;

const made = (iso: string, now: number) =>
  new Date(iso).toDateString() === new Date(now).toDateString() ? `made today ${clockTime(iso)}` : `made ${day(iso)}`;
const devicesWord = (n: number) => (n === 1 ? '1 device' : `${n} devices`);

/** A person's row: face, name, role, devices and what waits; a click opens their page (not yours: that is Account). */
export function PersonLine({ p, open, alone = false }: { p: PersonRow; open?: () => void; alone?: boolean }) {
  const body = (
    <>
      <span className={NAME}>
        <PersonFace name={p.display_name} you={p.you} here={p.here} />
        <span className="shrink-0 font-medium">{p.display_name}</span>
        {p.handle && <span className={HANDLE}>@{p.handle}</span>}
        {p.you && !alone && <YouBadge />}
        <PersonPlace p={p} />
      </span>
      <span className={ROLE_COL}>{alone ? null : ROLE[p.role]}</span>
      <span className={INFO_COL}>{alone || p.devices === null ? null : devicesWord(p.devices)}</span>
      <span className={ACTIONS}>
        <RowWaits p={p} />
      </span>
    </>
  );
  if (!open) return <li className={ROW}>{body}</li>;
  return (
    <li>
      <button type="button" onClick={open} aria-label={`Open ${p.display_name}`} className={`${ROW} w-full text-left hover:bg-hover/30`}>
        {body}
      </button>
    </li>
  );
}

export function InviteLine({ p, owner, w }: { p: Person; owner: boolean; w: ReturnType<typeof usePeopleWrites> }) {
  const now = useNow();
  const accepted = p.join_state === 'accepted';
  const { link } = inviteState(p, now);
  const left = accepted ? 'Accepted the invite · joins when their app opens' : <InviteExpiry key={p.invited_until} p={p} />;
  const { copied, copy } = useCopy();
  const cancel = useAction();
  const renew = useAction();
  const renewWord = p.join_state === 'expired' ? 'New link' : p.join_state === 'failed' ? 'Try again' : null;
  return (
    <li className={ROW}>
      <span className={NAME}>
        {accepted ? (
          <span className="grid size-7 shrink-0 place-items-center rounded-full border border-dashed border-border text-xs text-muted">
            {initials(p.display_name || p.account?.email || '') || '?'}
          </span>
        ) : (
          <span className="grid size-7 shrink-0 place-items-center rounded-full border border-border text-muted">
            <Link2 size={14} />
          </span>
        )}
        <span className="shrink-0">{accepted ? p.display_name || p.account?.email || 'Invite' : 'Invite link'}</span>
        {!accepted && p.join_state !== 'failed' && p.invited_at && <span className={HANDLE}>{made(p.invited_at, now)}</span>}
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
        {owner && renewWord && (
          <Button size="sm" variant="ghost" icon={<RotateCw />} busy={renew.busy} onClick={() => void renew.go(() => w.newLink(p.key))}>
            {renewWord}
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

function InviteExpiry({ p }: { p: Person }) {
  const now = useNow();
  return inviteState(p, now).left;
}
