import { afterEach, expect, it } from 'vitest';
import { useAccountWindows, useMembers } from '#src/index.ts';
import { mount, openStore, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const person = (key: string) => ({ key, display_name: key, role: 'member', removed: false, invited_until: null });

it("counts a person's paired devices, and gives a member no count for anyone else", async () => {
  const c = stubClient((method) => {
    if (method === 'people.list') return { people: [person('me'), person('p2')] };
    if (method === 'devices.list') return { devices: [{ id: 'a', person: 'me' }] };
    return {};
  });
  let seen: ReturnType<typeof useMembers> | undefined;
  function Shown() {
    seen = useMembers();
    return null;
  }
  await mount(openStore(c), <Shown />);
  await until(() => seen?.devicesRead && seen.joined.length === 2, 'the people and devices');
  expect(seen!.joined.map((p) => p.devices)).toEqual([1, null]);
});

it('drops the 5-hour window of an account whose readings show none', async () => {
  const account = { name: 'a', five_hour: null, weekly: null };
  const c = stubClient((method) => {
    if (method === 'accounts.list') return { accounts: [account] };
    if (method === 'stats.outlook') return { by_account: [{ account: 'a', five_hour: false }] };
    return {};
  });
  let seen: ReturnType<typeof useAccountWindows> | undefined;
  function Shown() {
    seen = useAccountWindows(account);
    return null;
  }
  await mount(openStore(c), <Shown />);
  await until(() => seen?.short.none, 'the window dropped');
  expect(seen!.long.none).toBe(false);
});
