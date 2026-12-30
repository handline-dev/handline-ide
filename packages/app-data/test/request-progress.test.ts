import { describe, expect, it } from 'vitest';
import type { InProgressRequest } from '@handline/client';
import { progressLine, progressMark, progressWork, requestsInProgress } from '#src/index.ts';

const nameOf = (agent: string) => agent.replace('studio.', '');
const work = (task: number, agent: string) => ({ task, title: `t${task}`, agent: `studio.${agent}` });
const request = (over: Partial<InProgressRequest>): InProgressRequest => ({
  task: 1,
  title: 'A request',
  workspace: null,
  state: 'running',
  since: null,
  later: false,
  running: [],
  stopped: [],
  next: null,
  ...over,
});
const said = (over: Partial<InProgressRequest>) => progressLine(request(over), nameOf);

describe('a request in progress', () => {
  it('names one, two or more agents that work on it, an agent once', () => {
    expect(said({ running: [work(2, 'mac')] }).text).toBe('mac is working on it');
    expect(said({ running: [work(2, 'mac'), work(3, 'mac')] }).text).toBe('mac is working on it');
    expect(said({ running: [work(2, 'mac'), work(3, 'phone')] }).text).toBe('mac and phone are working on it');
    expect(said({ running: [work(2, 'mac'), work(3, 'phone'), work(4, 'site')] }).text).toBe('mac and 2 more are working on it');
  });

  it('says why work stopped, a real stop before a pause', () => {
    const paused = { ...work(2, 'mac'), reason: 'paused' as const };
    const limit = { ...work(3, 'core'), reason: 'usage_limit' as const };
    const both = request({ state: 'stopped', stopped: [paused, limit] });
    expect(progressLine(both, nameOf)).toEqual({ text: '', stop: { text: 'core is at a usage limit', red: true } });
    expect(progressMark(both)).toBe('stopped');
    const own = request({ state: 'stopped', stopped: [paused] });
    expect(progressLine(own, nameOf).stop).toEqual({ text: 'mac paused', red: false });
    expect(progressMark(own)).toBe('paused');
    expect(said({ running: [work(2, 'mac')], stopped: [limit] })).toEqual({
      text: 'mac is working on it',
      stop: { text: 'core is at a usage limit', red: true },
    });
  });

  it('says whose work is ahead of the next task', () => {
    const next = { task: 2, title: 't2', agent: 'studio.lander' };
    expect(said({ state: 'up_next', next: { ...next, behind: 'other_work' } }).text).toBe("Up next · after lander's other work");
    expect(said({ state: 'up_next', next: { ...next, behind: 'other_request' } }).text).toBe("Up next · after lander's work");
    expect(said({ state: 'up_next', next: { ...next, agent: null, behind: null } }).text).toBe('Up next');
  });

  it('lists Later, Up next, running, stopped, and leaves out what waits on the person', () => {
    const limit = { ...work(3, 'core'), reason: 'usage_limit' as const };
    const list = [
      request({ task: 1, state: 'stopped', stopped: [limit] }),
      request({ task: 2 }),
      request({ task: 3, state: 'your_turn' }),
      request({ task: 4, state: 'up_next' }),
      request({ task: 5, state: 'your_turn', later: true }),
    ];
    expect(requestsInProgress(list).map((r) => r.task)).toEqual([5, 4, 2, 1]);
  });

  it('names the running and the stopped tasks when opened, else the one first in line', () => {
    const limit = { ...work(3, 'core'), reason: 'usage_limit' as const };
    const next = { task: 4, title: 't4', agent: 'studio.lander', behind: 'other_work' as const };
    expect(progressWork(request({ running: [work(2, 'mac')], stopped: [limit], next }), nameOf)).toEqual([
      { task: 2, title: 't2', mark: 'doing', note: 'mac', red: false },
      { task: 3, title: 't3', mark: 'stopped', note: 'core is at a usage limit', red: true },
    ]);
    expect(progressWork(request({ state: 'up_next', next }), nameOf)).toEqual([
      { task: 4, title: 't4', mark: 'queued', note: "After lander's other work", red: false },
    ]);
  });
});
