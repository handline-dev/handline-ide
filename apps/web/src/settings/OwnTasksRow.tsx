// When a device its person does not share takes their own tasks: under Share on its page, for that person only.
import { TriangleAlert } from 'lucide-react';
import { refused } from '#src/settings/DeviceControls.tsx';
import { Row } from '#src/settings/RegistryRow.tsx';
import { useDevices, type DeviceRow } from '#src/settings/data/devices.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { Select } from '#src/ui/Field.tsx';
import { Unfold } from '#src/ui/Grow.tsx';

const LABEL = 'Start my tasks here';
// eslint-disable-next-line handline/copy -- the agreed words
const NONE_STARTS = 'No device starts your tasks by itself';

export function OwnTasksRow({ row }: { row: DeviceRow }) {
  const { rows } = useDevices();
  const set = useSetOne(row.node!.id);
  const value = row.node?.own_tasks;
  const anyShared = rows.some((r) => r.node?.shared);
  const several = rows.filter((r) => r.runner).length > 1;
  const open = row.mine && !row.node?.shared && !!value && (several || value !== 'when_full');
  // With nothing shared, before and after the shared devices are the same: one choice, which keeps what is kept.
  const shown = !anyShared && value === 'first' ? 'when_full' : value;
  const noneStarts = !anyShared && rows.filter((r) => r.mine && r.node).every((r) => r.node?.own_tasks === 'picked');
  const note = noneStarts && (
    <span className="flex items-center gap-1.5 text-warning-text">
      <TriangleAlert size={12} aria-hidden />
      {NONE_STARTS}
    </span>
  );
  return (
    <Unfold open={open}>
      <Row label={LABEL} note={note || undefined}>
        <Select
          aria-label={LABEL}
          wrap="w-60"
          value={shown}
          onChange={(e) =>
            void set.setAsync('own_tasks', e.target.value as NonNullable<typeof value>, { device: row.node!.id }).catch(refused)
          }
        >
          {anyShared && <option value="first">Before shared devices</option>}
          <option value="when_full">{anyShared ? 'When no shared device is free' : 'Automatically'}</option>
          <option value="picked">Only when I pick it</option>
        </Select>
      </Row>
    </Unfold>
  );
}
