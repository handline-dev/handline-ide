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
  const ownUnshared = row.mine && !row.node?.shared;
  const open = ownUnshared && !!value && value !== 'solo' && (several || value !== 'together');
  const noneStarts = !anyShared && rows.filter((r) => r.mine && r.node).every((r) => r.node?.own_tasks === 'standby');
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
          value={value}
          onChange={(e) =>
            void set.setAsync('own_tasks', e.target.value as NonNullable<typeof value>, { device: row.node!.id }).catch(refused)
          }
        >
          <option value="together">{anyShared ? 'When no shared device is free' : 'Automatically'}</option>
          <option value="standby">Only when I pick it</option>
        </Select>
      </Row>
    </Unfold>
  );
}
