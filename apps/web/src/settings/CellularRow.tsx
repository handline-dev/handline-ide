// A Mac's limit on cellular data, on its page: its own person turns it off, everyone else reads it.
import { Row, rowId } from '#src/settings/RegistryRow.tsx';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { useLitRow } from '#src/settings/useLitRow.ts';
import { refused } from '#src/settings/DeviceControls.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

const LABEL = 'Limit on cellular data';
/* eslint-disable handline/copy -- the owner-approved words */
const NOTE = {
  on: 'Commits and copies wait. Also in Low Data Mode',
  off: 'Commits and copies use cellular data. Also in Low Data Mode',
};
/* eslint-enable handline/copy */

export function CellularRow({ row, lit }: { row: DeviceRow; lit?: string }) {
  const node = row.node!;
  const set = useSetOne(node.id);
  const shown = useLitRow(lit);
  const on = node.cellular_limit === true;
  return (
    <Row id={rowId('cellular_limit')} lit={shown === 'cellular_limit'} label={LABEL} note={on ? NOTE.on : NOTE.off}>
      <Toggle
        label={LABEL}
        on={on}
        disabled={!row.mine}
        onChange={(next) => void set.setAsync('cellular_limit', next, { device: node.id }).catch(refused)}
      />
    </Row>
  );
}
