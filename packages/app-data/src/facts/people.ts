// The cluster's people as both apps list them: those who joined, each with how many devices they paired, and the open invites.
import { useHello, useMe } from '@handline/app-react';
import { useMemo } from 'react';
import { useRead } from '#src/read.ts';

export function useMembers() {
  const q = useRead('people.list', {});
  const devices = useRead('devices.list', {}).data?.devices;
  const people = q.data?.people;
  // devices.list answers a member with their own devices only, so another person's count is not known to them: null.
  const owner = useHello()?.role === 'owner';
  const me = useMe();
  const lists = useMemo(() => {
    const all = (people ?? []).filter((p) => !p.removed);
    return {
      joined: all
        .filter((p) => p.invited_until === null)
        .map((p) => ({ ...p, devices: owner || p.key === me ? (devices ?? []).filter((d) => d.person === p.key).length : null })),
      invites: all.filter((p) => p.invited_until !== null),
    };
  }, [people, devices, owner, me]);
  return { q, ...lists, devicesRead: !!devices };
}
