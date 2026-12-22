// The People and devices list: each person, their devices under them, then the invite links still open.
import type { ReactNode } from 'react';
import { InviteLine, PersonLine } from '#src/settings/PersonLines.tsx';
import { usePeople, usePeopleWrites } from '#src/settings/data/people.ts';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { ClusterHead } from '#src/settings/ClusterList.tsx';

/** `devices`: the rows shown (recent ones); `row` draws one. A device whose person is not listed stands after everyone. */
export function PeopleDevicesList({ devices, row }: { devices: DeviceRow[]; row: (r: DeviceRow) => ReactNode }) {
  const { rows, invites, owner } = usePeople();
  const w = usePeopleWrites();
  const keys = new Set(rows.map((p) => p.key));
  const loose = devices.filter((r) => !r.person || !keys.has(r.person));
  return (
    <div className="@container flex flex-col">
      <ClusterHead />
      {rows.map((p) => (
        <div key={p.key} className="flex flex-col">
          <ul>
            <PersonLine p={p} owner={owner} w={w} />
          </ul>
          <div className="flex flex-col pl-6">{devices.filter((r) => r.person === p.key).map(row)}</div>
        </div>
      ))}
      {loose.length > 0 && <div className="flex flex-col">{loose.map(row)}</div>}
      {invites.length > 0 && (
        <ul>
          {invites.map((p) => (
            <InviteLine key={p.key} p={p} owner={owner} w={w} />
          ))}
        </ul>
      )}
    </div>
  );
}
