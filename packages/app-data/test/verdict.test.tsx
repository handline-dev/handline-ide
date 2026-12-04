import { afterEach, expect, it } from 'vitest';
import { keyOf, useRead, useVerdict } from '#src/index.ts';
import { DAEMON, mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

it('an answer settles only once the Requests rows are read again, so a row hidden until then does not come back', async () => {
  let okd = false;
  const stub = stubClient((m) => {
    if (m === 'requests.view')
      return { turn: okd ? [] : [{ task: 7 }], later: [], decided: [], decided_more: false, counts: { turn: 0, new: 0 } };
    if (m === 'task.ok') okd = true;
    return {};
  });
  const view = probe(() => useRead('requests.view', { decided_limit: 10 }));
  const verdict = probe(() => useVerdict(7));
  const { qc } = await mount(openStore(stub), [view.node, verdict.node]);
  await until(() => view.get().data, 'the first read');
  await verdict.get().ok(1);
  expect(qc.getQueryData<{ turn: unknown[] }>(keyOf(DAEMON, 'requests.view', { decided_limit: 10 }))?.turn).toEqual([]);
});
