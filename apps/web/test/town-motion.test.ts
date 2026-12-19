import { describe, expect, it } from 'vitest';
import type { AgentView, Workspace } from '@handline/client';
import type { Activity } from '@handline/app-core/shared';
import { townOf } from '#src/town/model.ts';
import { motionOf } from '#src/town/motion.ts';
import { BEAT_MS, beatAt, frameAt, framesOf, screenKind } from '#src/town/monitors.tsx';

describe('motionOf', () => {
  it('reads while its newest call looks at things, and while it has called nothing yet', () => {
    for (const doing of ['Read go/main.go', 'Grep callers of stepped', 'Glob', 'WebFetch the docs', 'WebSearch', null, '  '])
      expect(motionOf('working', doing), String(doing)).toBe('reading');
  });

  it('writes while its newest call changes a file', () => {
    for (const doing of ['Edit fix the bound', 'Write a new test', 'MultiEdit two files', 'NotebookEdit'])
      expect(motionOf('working', doing), doing).toBe('writing');
  });

  it('runs something for a command, a subagent or any other tool', () => {
    for (const doing of ['Bash Run the tests', 'Agent Review the change', 'Task', 'Skill', 'TodoWrite plan'])
      expect(motionOf('working', doing), doing).toBe('running');
  });

  it('reads an MCP tool by its own name, after the server', () => {
    expect(motionOf('working', 'mcp__docs__search_docs pairing')).toBe('reading');
    expect(motionOf('working', 'mcp__drive__update_file the plan')).toBe('writing');
    expect(motionOf('working', 'mcp__sim__tap the button')).toBe('running');
  });

  it('runs while background work goes on at its prompt with no call of its own', () => {
    expect(motionOf('working', null, { background: true })).toBe('running');
    expect(motionOf('working', 'Edit the file', { background: true })).toBe('writing');
  });

  it('reads while its session starts, as one thinking', () => {
    expect(motionOf('waking', null)).toBe('reading');
  });

  it('waits for the founder, and sits still in every other state', () => {
    expect(motionOf('you', 'Read the file')).toBe('waiting');
    for (const a of ['asleep', 'held', 'error', 'resting'] satisfies Activity[]) expect(motionOf(a, 'Bash x'), a).toBeNull();
  });
});

describe('townOf motion', () => {
  it("moves each person by the agents list's doing line and state, not by its task's title", () => {
    const ws = { key: 'w', name: 'core', folder: '', folders: [], added_folders: [], lead: null } as unknown as Workspace;
    const agent = (key: string, more: object) =>
      ({ key, name: key, workspace: 'w', state: 'idle', status: null, task: null, doing: null, ...more }) as unknown as AgentView;
    const t = townOf({
      workspaces: [ws],
      agents: [
        agent('a', { state: 'running', task: { id: 7, title: 'Read the notes' }, doing: { text: 'Edit notes.md', at: '' } }),
        agent('b', { background: [{ kind: 'shell' }] }),
        agent('c', {}),
      ],
      turn: [],
      counts: {},
    });
    expect(t.houses[0].people.map((p) => [p.key, p.motion])).toEqual([
      ['a', 'writing'],
      ['b', 'running'],
      ['c', null],
    ]);
  });
});

describe('screens', () => {
  it('run a line up at a time, or type a letter at a time, before starting over', () => {
    expect([framesOf('scroll', 10), framesOf('terminal', 30)]).toEqual([12, 12]);
    // Six lines of a screen 16 wide: each at least 3 letters, none past its width.
    const typed = framesOf('type', 16);
    expect(typed).toBeGreaterThanOrEqual(18);
    expect(typed).toBeLessThanOrEqual(96);
  });

  it('show the frame of the moment, stepping at its kind pace and starting over', () => {
    expect([frameAt('scroll', 12, 0), frameAt('scroll', 12, 179), frameAt('scroll', 12, 180), frameAt('scroll', 12, 12 * 180)]).toEqual([
      0, 0, 1, 0,
    ]);
    expect(frameAt('terminal', 12, 130)).toBe(1);
    expect(frameAt('type', 0, 1000)).toBe(0);
  });

  it('brighten and dim in steps around their steady light, each agent on its own beat, never dark', () => {
    const at = (key: string) => Array.from({ length: 40 }, (_, i) => beatAt(key, i * BEAT_MS));
    const [a, b] = [at('studio.api'), at('studio.web')];
    expect(Math.min(...a)).toBeGreaterThanOrEqual(0.5);
    expect(Math.max(...a)).toBeLessThanOrEqual(1.5);
    expect(Math.max(...a) - Math.min(...a)).toBeGreaterThan(0.5);
    expect(Math.abs(a.reduce((s, v) => s + v, 0) / a.length - 1)).toBeLessThan(0.1);
    expect(a).not.toEqual(b);
    expect(beatAt('studio.api', BEAT_MS + 1)).toBe(beatAt('studio.api', 2 * BEAT_MS - 1));
  });

  it('show what their agent does: scrolling text, a line typing out, a terminal', () => {
    expect([screenKind('reading'), screenKind('writing'), screenKind('running'), screenKind(null)]).toEqual([
      'scroll',
      'type',
      'terminal',
      'scroll',
    ]);
  });

  it('show a still page while a web page is open, whatever the agent does', () => {
    const page = { page: true };
    expect([screenKind('writing', page), screenKind(null, page)]).toEqual(['page', 'page']);
    expect(framesOf('page', 20)).toBe(1);
  });
});
