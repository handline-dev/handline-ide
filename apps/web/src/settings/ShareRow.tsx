// Sharing, on a device's page: whether that Mac lends itself; only its own person sets the lend, everyone else reads it.
import { useRead } from '@handline/app-data';
import { type DeviceRow } from '#src/settings/data/devices.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { Row } from '#src/settings/RegistryRow.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { Select } from '#src/ui/Field.tsx';
import { narrows, useNarrowShare } from '#src/settings/NarrowShare.tsx';

type Lend = 'off' | 'team' | 'people';

const LENDS: Record<Lend, string> = { off: 'Off', team: 'Whole team', people: 'Named people' };

/** A Mac's lend: a select for its own person, else its value and who set it. */
export function LendRow({ row }: { row: DeviceRow }) {
  const node = row.node!.id;
  const item = useRead('settings.list', { device: node }).data?.settings.find((s) => s.key === 'share');
  const people = useRead('people.list', {}).data?.people ?? [];
  const set = useSetOne(node);
  const { narrow, busy } = useNarrowShare(node, row.name);
  const value = (item?.value ?? item?.default ?? 'off') as Lend;
  const change = (next: Lend) => {
    if (!narrows(value, next)) return set.set('share', next, { device: node });
    void narrow(next, () => set.setAsync('share', next, { device: node })).catch((e) => toastFailed('Share', e));
  };
  const by = item?.changed_by ?? row.person;
  const who = people.find((p) => p.key === by)?.display_name.split(' ')[0];
  return (
    <Row
      label="Share this Mac"
      end={
        row.mine ? (
          <Select
            wrap="w-32"
            aria-label={`Share ${row.name}`}
            value={value}
            disabled={!item || busy}
            onChange={(e) => change(e.target.value as Lend)}
          >
            {(Object.keys(LENDS) as Lend[]).map((l) => (
              <option key={l} value={l}>
                {LENDS[l]}
              </option>
            ))}
          </Select>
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
