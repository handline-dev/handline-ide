/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > People: the people of the cluster with their role, devices and what waits between you, the invites still open, and Add person.
// An owner opens another person's row to their AI accounts; a member only views.
import { UserPlus } from 'lucide-react';
import { useState } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { ListLoading } from '#src/ui/Loading.tsx';
import { openAddPerson } from '#src/settings/AddPerson.tsx';
import { InviteLine, PersonLine } from '#src/settings/PersonLines.tsx';
import { PersonPage } from '#src/settings/PersonPage.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { useAlone } from '#src/settings/data/devices.ts';
import { usePeople, usePeopleWrites } from '#src/settings/data/people.ts';

export function PeopleTab() {
  const { q, rows, invites, mine, owner } = usePeople();
  const w = usePeopleWrites();
  const alone = useAlone();
  const [open, setOpen] = useState<string | null>(null);
  const person = rows.find((r) => r.key === open);
  if (person) return <PersonPage p={person} owner={owner} back={() => setOpen(null)} />;
  return (
    <SettingsPage
      keep="settings-people"
      title="People"
      about={alone ? 'Invite someone to work with you.' : 'Everyone in this team. Open a person to see their role, devices and accounts.'}
      action={
        owner && (
          <Button variant="primary" icon={<UserPlus />} onClick={() => void openAddPerson({ named: !!mine?.handle })}>
            Add person
          </Button>
        )
      }
    >
      {q.isPending && <ListLoading rows={3} label="Loading people" />}
      {q.isError && <LoadFailed what="People" retry={() => void q.refetch()} error={q.error} busy={q.isFetching} />}
      <ul className="@container flex flex-col divide-y divide-border rounded-xl border border-border bg-bg">
        {rows.map((p) => (
          <PersonLine key={p.key} p={p} alone={alone} open={p.you ? undefined : () => setOpen(p.key)} />
        ))}
        {invites.map((p) => (
          <InviteLine key={p.key} p={p} owner={owner} w={w} />
        ))}
      </ul>
    </SettingsPage>
  );
}
