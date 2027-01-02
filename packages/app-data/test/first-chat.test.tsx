import { act } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { useFirstChat } from '#src/index.ts';
import { port } from '#src/port.ts';
import { mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(async () => {
  await unmount();
  port().kept.write('first-chat', undefined);
});

const PICK = { chat: 'c1', folder: '/work/site', name: 'site', machine: 'm2' };

/** A daemon whose new workspace's lead needs a login while `login.needed` is set. */
function daemon(login: { needed: boolean }, opState = 'done') {
  return stubClient((method) => {
    if (method === 'workspace.create') return { operation: 'op1' };
    if (method === 'operation.get') return { state: opState, result: { agent: 'site/lead', registered: opState === 'failed' } };
    if (method === 'workspaces.list') return { workspaces: [{ key: 'ws1', name: 'site' }] };
    if (method === 'agents.list')
      return {
        agents: [{ key: 'a1', name: 'lead', workspace: 'ws1', needs_login: login.needed ? { vendor: 'claude', accounts: [] } : null }],
      };
    if (method === 'people.list') return { people: [] };
    return {};
  });
}
const continues = (s: ReturnType<typeof daemon>) => s.calls.filter((c) => c.method === 'chats.continue').map((c) => c.params);

describe('the chat picked on the first run', () => {
  it('is handed to the new lead once, with the machine, when the workspace is made', async () => {
    const stub = daemon({ needed: false });
    const v = probe(() => useFirstChat());
    await mount(openStore(stub), v.node);
    act(() => v.get().start(PICK));
    await until(() => continues(stub).length === 1, 'the takeover');
    expect(continues(stub)[0]).toMatchObject({ agent: 'a1', chat: 'c1', machine: 'm2', request_id: 'first-chat:op1' });
    await until(() => v.get().pick === null, 'the pick dropped after the takeover');
  });

  it('waits while the lead has no AI account, and is sent once one is connected', async () => {
    const login = { needed: true };
    const stub = daemon(login, 'failed');
    const v = probe(() => useFirstChat());
    await mount(openStore(stub), v.node);
    act(() => v.get().start(PICK));
    await until(() => v.get().state === 'waiting-login', 'the wait');
    expect(continues(stub)).toHaveLength(0);
    login.needed = false;
    stub.emit({ type: 'agent.changed', topic: 'agents' });
    stub.gap();
    await until(() => continues(stub).length === 1, 'the takeover after the login');
  });

  it('is still kept after a restart, and sent when the app is up again', async () => {
    const login = { needed: true };
    const first = daemon(login, 'failed');
    const v = probe(() => useFirstChat());
    await mount(openStore(first), v.node);
    act(() => v.get().start(PICK));
    await until(() => v.get().state === 'waiting-login', 'the wait');
    await unmount();
    login.needed = false;
    const second = daemon(login, 'failed');
    const again = probe(() => useFirstChat());
    // Read before the app is up again: once it is, the takeover may already have sent the pick and dropped it.
    expect(port().kept.read('first-chat', null)).toMatchObject({ chat: 'c1', operation: 'op1' });
    await mount(openStore(second), again.node);
    await until(() => continues(second).length === 1, 'the takeover after the restart');
    expect(continues(second)[0]).toMatchObject({ chat: 'c1', request_id: 'first-chat:op1' });
    expect(continues(first)).toHaveLength(0);
  });
});
