// Settings > Sharing: when the main Mac's heavy runs go to a lent Mac (one of three tiles), and, per other Mac, whether it lends itself;
// only that Mac's person sets its lend, everyone else reads it.
import { useRead } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { Gauge, Laptop, Network } from 'lucide-react';
import type { ReactNode } from 'react';
import { useDevices, type DeviceRow } from '#src/settings/data/devices.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { Select } from '#src/ui/Field.tsx';

type Policy = 'always' | 'busy' | 'never';
type Lend = 'idle' | 'always' | 'never';

const POLICIES: { value: Policy; name: string; line: string; icon: ReactNode }[] = [
  { value: 'always', name: 'Always share', line: 'Whenever a lent Mac is free', icon: <Network size={28} /> },
  { value: 'busy', name: 'Share when busy', line: 'Only when the main Mac is busy', icon: <Gauge size={28} /> }, // copy-ok: the agreed design's words
  { value: 'never', name: 'Never share', line: 'Everything stays on the main Mac', icon: <Laptop size={28} /> },
];

const LENDS: Record<Lend, string> = { idle: 'When idle', always: 'Always', never: 'Never' };

export function SharingTab() {
  const owner = useHello()?.role === 'owner';
  const policy = useRead('settings.list', {}).data?.settings.find((s) => s.key === 'sharing');
  const { rows } = useDevices();
  const set = useSetOne();
  const main = rows.find((r) => r.master);
  const others = rows.filter((r) => !r.master && r.runner && r.node);
  const picked = (policy?.value ?? policy?.default ?? 'busy') as Policy;
  return (
    <SettingsPage keep="settings-sharing" title="Sharing">
      {/* eslint-disable-next-line handline/copy -- the agreed design's words */}
      <Section title={`Share heavy runs from the main Mac${main ? ` (${main.name})` : ''}: tests, builds, image work`}>
        <div role="radiogroup" aria-label="Sharing" className="grid grid-cols-3 gap-3 pt-1">
          {POLICIES.map((p) => {
            const on = p.value === picked;
            return (
              <button
                key={p.value}
                type="button"
                role="radio"
                aria-checked={on}
                disabled={!owner || !policy}
                onClick={() => !on && set.set('sharing', p.value)}
                className={`flex flex-col items-center gap-2 rounded-lg border px-3 py-5 text-center outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-default ${
                  on ? 'border-accent bg-accent/10' : 'border-border hover:border-muted'
                }`}
              >
                <span className={on ? 'text-accent' : 'text-muted'}>{p.icon}</span>
                <span className="text-sm font-medium text-fg">{p.name}</span>
                <span className="text-xs text-muted">{p.line}</span>
              </button>
            );
          })}
        </div>
      </Section>
      {others.length > 0 && (
        <Section title="Lend to the main Mac">
          <div className="border-t border-border">
            {others.map((r) => (
              <LendRow key={r.id} row={r} />
            ))}
          </div>
        </Section>
      )}
    </SettingsPage>
  );
}

/** A Mac's lend: a select for its own person, else its value and who set it. */
function LendRow({ row }: { row: DeviceRow }) {
  const node = row.node!.id;
  const item = useRead('settings.list', { device: node }).data?.settings.find((s) => s.key === 'lend');
  const people = useRead('people.list', {}).data?.people ?? [];
  const set = useSetOne(node);
  const value = (item?.value ?? item?.default ?? 'never') as Lend;
  const by = item?.changed_by ?? row.person;
  const who = people.find((p) => p.key === by)?.display_name.split(' ')[0];
  return (
    <Row
      label={row.name}
      end={
        row.mine ? (
          <div className="w-32">
            <Select
              aria-label={`Lend ${row.name}`}
              value={value}
              disabled={!item}
              onChange={(e) => set.set('lend', e.target.value as Lend, { device: node })}
            >
              {(Object.keys(LENDS) as Lend[]).map((l) => (
                <option key={l} value={l}>
                  {LENDS[l]}
                </option>
              ))}
            </Select>
          </div>
        ) : (
          <span className="text-muted">
            {LENDS[value]}
            {who && ` · set by ${who}`}
          </span>
        )
      }
    >
      {null}
    </Row>
  );
}
