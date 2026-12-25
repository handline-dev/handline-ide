// Sharing, in Devices: the one line at the bottom for when the main Mac's heavy runs go to a lent Mac, and on a device's page whether that
// Mac lends itself; only its own person sets the lend, everyone else reads it.
import { ChevronDown } from 'lucide-react';
import { useRead } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { useDevices, type DeviceRow } from '#src/settings/data/devices.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { Row } from '#src/settings/RegistryRow.tsx';
import { Select } from '#src/ui/Field.tsx';

type Policy = 'always' | 'busy' | 'never';
type Lend = 'idle' | 'always' | 'never';

const POLICIES: Record<Policy, string> = { always: 'Always', busy: 'When busy', never: 'Never' };
const LENDS: Record<Lend, string> = { idle: 'When idle', always: 'Always', never: 'Never' };

/** `Share heavy runs from mac · When busy ▾`: an owner picks, a member reads. Nothing while there are no other Macs to lend. */
export function SharingLine() {
  const owner = useHello()?.role === 'owner';
  const policy = useRead('settings.list', {}).data?.settings.find((s) => s.key === 'sharing');
  const { rows } = useDevices();
  const set = useSetOne();
  const main = rows.find((r) => r.master);
  if (!main || !rows.some((r) => !r.master && r.runner && r.node)) return null;
  const picked = (policy?.value ?? policy?.default ?? 'busy') as Policy;
  return (
    <div className="flex items-center gap-3 rounded-xl border border-border bg-bg px-4 py-2.5 text-sm">
      <span className="text-fg">Share heavy runs from {main.name}</span>
      <span className="text-muted">·</span>
      {owner ? (
        <div className="relative w-36">
          <ChevronDown size={14} className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 text-muted" aria-hidden />
          <Select
            className="appearance-none pr-7"
            aria-label="Share heavy runs"
            value={picked}
            disabled={!policy}
            onChange={(e) => set.set('sharing', e.target.value as Policy)}
          >
            {(Object.keys(POLICIES) as Policy[]).map((p) => (
              <option key={p} value={p}>
                {POLICIES[p]}
              </option>
            ))}
          </Select>
        </div>
      ) : (
        <span className="text-muted">{POLICIES[picked]}</span>
      )}
    </div>
  );
}

/** A Mac's lend: a select for its own person, else its value and who set it. */
export function LendRow({ row }: { row: DeviceRow }) {
  const node = row.node!.id;
  const item = useRead('settings.list', { device: node }).data?.settings.find((s) => s.key === 'lend');
  const people = useRead('people.list', {}).data?.people ?? [];
  const set = useSetOne(node);
  const value = (item?.value ?? item?.default ?? 'never') as Lend;
  const by = item?.changed_by ?? row.person;
  const who = people.find((p) => p.key === by)?.display_name.split(' ')[0];
  return (
    <Row
      label="Lend to the main Mac"
      end={
        row.mine ? (
          <div className="relative w-32">
            <ChevronDown size={14} className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 text-muted" aria-hidden />
            <Select
              className="appearance-none pr-7"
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
