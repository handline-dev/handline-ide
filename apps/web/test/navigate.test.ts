import { describe, expect, it } from 'vitest';
import { routeOf } from '#src/layout/navigate.ts';

const at = (screen: string, id = '', event = 'menu') => routeOf({ screen, id, event });

describe('where a navigate from the shell goes', () => {
  it('opens the menu items: Settings, Agents, Requests, Tasks, Usage', () => {
    expect(at('settings')).toEqual({ to: 'settings' });
    expect(at('team')).toEqual({ to: 'agents' });
    expect(at('requests')).toEqual({ to: 'page', opens: 'requests', label: 'Requests' });
    expect(at('tasks')).toEqual({ to: 'page', opens: 'tasks', label: 'Tasks' });
    expect(at('stats')).toEqual({ to: 'page', opens: 'usage', label: 'Usage' });
  });

  it("switches the mode by View's IDE and Town, and nothing for another id", () => {
    expect(at('mode', 'ide')).toEqual({ to: 'mode', mode: 'ide' });
    expect(at('mode', 'town')).toEqual({ to: 'mode', mode: 'town' });
    expect(at('mode', 'other')).toBeNull();
  });

  it('opens a notice of a machine in Settings > Devices and of an account in Usage', () => {
    expect(at('devices', '', 'notice')).toEqual({ to: 'settings', section: 'devices' });
    expect(at('usage', '', 'notice')).toEqual({ to: 'page', opens: 'usage', label: 'Usage' });
  });

  it("opens the tray's Your turn as Requests", () => {
    expect(at('inbox', '', 'tray')).toEqual({ to: 'page', opens: 'requests', label: 'Requests' });
  });

  it("opens a notice's agent, task, proposal or account", () => {
    expect(at('agent', 'ada', 'stall')).toEqual({ to: 'agent', key: 'ada' });
    expect(at('task', '42', 'task_done')).toEqual({ to: 'page', opens: 'task:42', label: 'T42' }); // local-ref-ok: the label format
    expect(at('tasks', '42', 'task_done')).toEqual({ to: 'page', opens: 'task:42', label: 'T42' }); // local-ref-ok: the label format
    expect(at('proposals', '7', 'proposal.raised')).toEqual({ to: 'page', opens: 'proposal:7', label: 'Proposal 7' });
    expect(at('account', 'work', 'account_out')).toEqual({ to: 'page', opens: 'usage', label: 'Usage' });
    expect(at('inbox', '311', 'prompt_asked')).toEqual({ to: 'page', opens: 'requests', label: 'Requests' });
  });

  it('takes a join link, and leaves what it cannot open', () => {
    expect(at('join', 'https://example.test/j', 'open-url')).toEqual({ to: 'join', link: 'https://example.test/j' });
    expect(at('join')).toBeNull();
    expect(at('agent')).toBeNull();
    expect(at('task', 'x')).toEqual({ to: 'page', opens: 'tasks', label: 'Tasks' });
    expect(at('elsewhere', '1')).toBeNull();
  });
});
