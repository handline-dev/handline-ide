// Settings > People: the people of the cluster with their role, devices and what waits between you, the invites still open, and Add person.
// An owner opens another person's row to their AI accounts; a member only views.
import { UserPlus } from 'lucide-react';
import { useState } from 'react';
import { useAccounts } from '@handline/app-data';
import { AccountCards, useOpenCards } from '#src/usage/AccountsTab.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { ListLoading } from '#src/ui/Loading.tsx';
import { openAddPerson } from '#src/settings/AddPerson.tsx';
import { InviteLine, PersonLine } from '#src/settings/PersonLines.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { usePeople, usePeopleWrites, type PersonRow } from '#src/settings/data/people.ts';

export function PeopleTab() {
  const { q, rows, invites, mine, owner } = usePeople();
  const w = usePeopleWrites();
  const [open, setOpen] = useState<string | null>(null);
  return (
    <SettingsPage
      keep="settings-people"
      title="People"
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
      <div className="@container flex flex-col border-t border-border">
        {rows.map((p) => (
          <div key={p.key} className="flex flex-col">
            <ul>
              <PersonLine
                p={p}
                owner={owner}
                w={w}
                open={open === p.key}
                toggle={owner && !p.you ? () => setOpen(open === p.key ? null : p.key) : undefined}
              />
            </ul>
            {owner && !p.you && (
              <Unfold open={open === p.key}>
                <TheirAccounts p={p} />
              </Unfold>
            )}
          </div>
        ))}
        {invites.length > 0 && (
          <ul>
            {invites.map((p) => (
              <InviteLine key={p.key} p={p} owner={owner} w={w} />
            ))}
          </ul>
        )}
      </div>
    </SettingsPage>
  );
}

/** A person's AI accounts, opened under their row. */
function TheirAccounts({ p }: { p: PersonRow }) {
  const all = useAccounts().data?.accounts ?? [];
  const theirs = all.filter((a) => a.person?.key === p.key);
  const cards = useOpenCards(theirs);
  return (
    <div className="flex flex-col pl-6">
      {theirs.length === 0 ? (
        <p className="border-b border-border py-3 text-sm text-muted">No AI accounts</p>
      ) : (
        <AccountCards accounts={theirs} cards={cards} />
      )}
    </div>
  );
}
