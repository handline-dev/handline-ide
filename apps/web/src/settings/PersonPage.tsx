/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > People > one person: their role, the devices they use, their AI accounts and the work waiting between you and them. An owner
// changes the role and removes them (Remove, beside the name); a member only views.
import { Cpu, KeyRound, ListChecks, Trash2, UserCog } from 'lucide-react';
import { useAccounts, useRead } from '@handline/app-data';
import { AccountCards, useOpenCards } from '#src/usage/AccountsTab.tsx';
import { Button } from '#src/ui/Button.tsx';
import { confirm } from '#src/ui/modal.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';
import { useClusterName } from '#src/connection/clusters.tsx';
import { PersonFace } from '#src/settings/PersonFace.tsx';
import { TaskRows } from '#src/settings/PersonWaits.tsx';
import { SettingsBar } from '#src/settings/SettingsBar.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { usePeopleWrites, type PersonRow } from '#src/settings/data/people.ts';

const ROLES = ['member', 'owner'] as const;
const ROLE_WORD = { owner: 'Owner', member: 'Member' } as const;
const macsWord = (n: number) => (n === 1 ? 'Their 1 Mac leaves' : n ? `Their ${n} Macs leave` : 'Their Macs leave');

export function PersonPage({ p, owner, back }: { p: PersonRow; owner: boolean; back: () => void }) {
  const w = usePeopleWrites();
  const cluster = useClusterName()?.name || 'the team';
  const devices = (useRead('devices.list', {}).data?.devices ?? []).filter((d) => d.person === p.key);
  const theirs = (useAccounts().data?.accounts ?? []).filter((a) => a.person?.key === p.key);
  const cards = useOpenCards(theirs);
  const { on_you: onYou = [], on_them: onThem = [] } = p.waits ?? {};
  const askRemove = () =>
    void confirm({
      title: `Remove ${p.display_name}?`,
      message: (
        <ul className="list-disc pl-5">
          <li>
            {macsWord(p.devices ?? 0)} {cluster}
          </li>
          <li>{'Their AI accounts are logged out and removed' /* copy-ok: what person.remove does, in the approved design's words */}</li>
          <li>Agents and tasks stay</li>
        </ul>
      ),
      confirmText: 'Remove',
      danger: true,
      icon: <Trash2 />,
      run: () => w.remove(p.key).then(back),
    });
  return (
    <SettingsPage
      keep={`settings-person-${p.key}`}
      bar={
        <SettingsBar
          title={p.display_name}
          icon={<PersonFace name={p.display_name} here={p.here} />}
          back={back}
          backTo="People"
          end={
            owner &&
            !p.you && (
              <Button variant="danger" icon={<Trash2 />} onClick={askRemove}>
                Remove
              </Button>
            )
          }
        />
      }
    >
      <Section title="Role" icon={<UserCog size={16} />}>
        <Row label={p.handle ? `@${p.handle}` : p.display_name}>
          {owner && !p.you ? (
            <Segmented
              label={`${p.display_name}'s role`}
              value={p.role}
              options={ROLES}
              word={(r) => ROLE_WORD[r]}
              onChange={(role) => void w.setRole(p.key, role)}
            />
          ) : (
            <span className="text-muted">{ROLE_WORD[p.role]}</span>
          )}
        </Row>
      </Section>
      <Section title="Devices" icon={<Cpu size={16} />}>
        {devices.length === 0 && <p className="px-4 py-3 text-sm text-muted">No devices</p>}
        {devices.map((d) => (
          <Row key={d.id} label={d.name}>
            <span className="text-muted">{d.connected ? 'Connected' : 'Away'}</span>
          </Row>
        ))}
      </Section>
      {owner && (
        <Section title="AI accounts" icon={<KeyRound size={16} />}>
          {theirs.length === 0 ? (
            <p className="px-4 py-3 text-sm text-muted">No AI accounts</p>
          ) : (
            <AccountCards accounts={theirs} cards={cards} />
          )}
        </Section>
      )}
      <Section title="Work waiting" icon={<ListChecks size={16} />}>
        {onYou.length === 0 && onThem.length === 0 && <p className="px-4 py-3 text-sm text-muted">Nothing waits between you</p>}
        {onYou.length > 0 && (
          <div className="flex flex-col gap-1 p-2">
            <span className="px-2 text-xs text-muted">{onYou.length} wait on you</span>
            <TaskRows ids={onYou} />
          </div>
        )}
        {onThem.length > 0 && (
          <div className="flex flex-col gap-1 p-2">
            <span className="px-2 text-xs text-muted">You wait on {onThem.length}</span>
            <TaskRows ids={onThem} />
          </div>
        )}
      </Section>
    </SettingsPage>
  );
}
