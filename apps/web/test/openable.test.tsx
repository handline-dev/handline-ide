import { act, type DragEvent, type KeyboardEvent, type MouseEvent } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { howIn, PaneAgent, PaneOpen, setShownWorkspace, type How } from '#src/layout/openTab.tsx';
import { openItems } from '#src/layout/openItems.ts';
import { useOpenable } from '#src/layout/openable.tsx';
import { initial, panes, reduce, whereTo, type Action } from '#src/layout/tree.ts';
import { openFrom } from '#src/layout/openFrom.ts';
import { HOLD, useSpringOpen } from '#src/ui/springOpen.ts';
import { openSettings, settingsOpen } from '#src/settings/open.ts';
import { readFileSync } from 'node:fs';

let root: Root;
beforeEach(() => {
  const el = document.createElement('div');
  document.body.append(el);
  root = createRoot(el);
});
afterEach(() => act(() => root.unmount()));

/** Renders `use` inside a pane whose opens are recorded. */
function mount<T>(use: () => T, agent?: string) {
  const opened: [string, How | undefined][] = [];
  const out = {} as { current: T };
  function Probe() {
    out.current = use();
    return null;
  }
  act(() =>
    root.render(
      <PaneOpen.Provider value={(opens, how) => opened.push([opens, how])}>
        <PaneAgent.Provider value={agent}>
          <Probe />
        </PaneAgent.Provider>
      </PaneOpen.Provider>,
    ),
  );
  return { out, opened };
}

const mouse = (over: Partial<MouseEvent> = {}) => ({ button: 0, preventDefault() {}, stopPropagation() {}, ...over }) as MouseEvent;

describe('openItems', () => {
  it('offers the three ways to open, and a task its T-number to copy', () => {
    expect(openItems('task:8503').map((i) => i.label)).toEqual(['Open in new tab', 'Open to the side', 'Open below', 'Copy T8503']);
  });
  it('a web page offers the built-in browser, the external one and its link', () => {
    expect(openItems('web:https://example.com/a').map((i) => i.label)).toEqual([
      'Open in built-in browser',
      'Open in external browser',
      'Copy link',
    ]);
  });
  it('a file copies its path; a plain kind has only the ways to open', () => {
    expect(openItems('file:docs/a.md').at(-1)).toEqual({ id: 'copy', label: 'Copy path', text: 'docs/a.md', name: 'the path' });
    expect(openItems('diff')).toHaveLength(3);
  });
});

describe('useOpenable', () => {
  it('a click opens here; Cmd, Ctrl or a middle click a new tab; Option beside', () => {
    const here = vi.fn();
    const { out, opened } = mount(() => useOpenable('task:1', { here }));
    out.current.onClick(mouse());
    out.current.onClick(mouse({ metaKey: true }));
    out.current.onClick(mouse({ ctrlKey: true }));
    out.current.onAuxClick(mouse({ button: 1 }));
    out.current.onAuxClick(mouse({ button: 2 }));
    out.current.onClick(mouse({ altKey: true }));
    expect(here).toHaveBeenCalledOnce();
    expect(opened).toEqual([
      ['task:1', 'tab'],
      ['task:1', 'tab'],
      ['task:1', 'tab'],
      ['task:1', 'side'],
    ]);
  });

  it('Option+Enter opens beside, Cmd+Enter a new tab; plain Enter is a button’s own click, but opens a div', () => {
    const { out, opened } = mount(() => useOpenable('diff'));
    const key = (tag: string, over: Partial<KeyboardEvent> = {}) =>
      ({ key: 'Enter', currentTarget: document.createElement(tag), preventDefault() {}, ...over }) as unknown as KeyboardEvent;
    out.current.onKeyDown(key('button', { altKey: true }));
    out.current.onKeyDown(key('button', { metaKey: true }));
    out.current.onKeyDown(key('button'));
    out.current.onKeyDown(key('div'));
    expect(opened).toEqual([
      ['diff', 'side'],
      ['diff', 'tab'],
      ['diff', 'here'],
    ]);
  });

  it('`here` takes a plain open; `onOpen` runs before each, `focus` a drag’s too, and a drag carries what it opens', () => {
    const here = vi.fn();
    const onOpen = vi.fn();
    const focus = vi.fn();
    const { out, opened } = mount(() => useOpenable('chat:a', { here, onOpen, focus }));
    out.current.onClick(mouse());
    out.current.onClick(mouse({ altKey: true }));
    expect(here).toHaveBeenCalledOnce();
    expect(opened).toEqual([['chat:a', 'side']]);
    const setData = vi.fn();
    out.current.onDragStart?.({ dataTransfer: { setData, effectAllowed: '' } } as unknown as DragEvent);
    expect(onOpen).toHaveBeenCalledTimes(2);
    expect(focus).toHaveBeenCalledTimes(3);
    expect(setData.mock.calls.some(([, v]) => String(v).includes('chat:a'))).toBe(true);
  });

  it('a right-click has the app’s menu, unless the element has its own; nothing to open, no drag nor menu', () => {
    expect(mount(() => useOpenable('diff')).out.current.onContextMenu).toBeTypeOf('function');
    expect(mount(() => useOpenable('diff', { menu: false })).out.current.onContextMenu).toBeUndefined();
    const none = mount(() => useOpenable(null, { here: () => {} })).out.current;
    expect(none.onDragStart).toBeUndefined();
    expect(none.onContextMenu).toBeUndefined();
  });
});

describe('a link dragged', () => {
  it("names the agent of the pane it came from, when it is a page's", () => {
    const dragged = (opens: string) => {
      const { out } = mount(() => useOpenable(opens), 'bob');
      const setData = vi.fn();
      out.current.onDragStart?.({ dataTransfer: { setData, effectAllowed: '' } } as unknown as DragEvent);
      return JSON.parse(String(setData.mock.calls[0][1])) as unknown;
    };
    expect(dragged('web:http://localhost:8731/')).toEqual({ open: { opens: 'web:http://localhost:8731/', from: 'bob', title: '' } });
    expect(dragged('task:1')).toEqual({ open: { opens: 'task:1', title: '' } });
  });
});

describe('spring-open', () => {
  const files = { dataTransfer: { types: ['Files'] } } as unknown as DragEvent;

  it('opens once, after the hold', () => {
    vi.useFakeTimers();
    const open = vi.fn();
    const { out } = mount(() => useSpringOpen(open));
    act(() => out.current.props.onDragEnter(files));
    act(() => {
      vi.advanceTimersByTime(HOLD - 1);
    });
    expect(open).not.toHaveBeenCalled();
    act(() => {
      vi.advanceTimersByTime(HOLD * 2);
    });
    expect(open).toHaveBeenCalledOnce();
    vi.useRealTimers();
  });

  it('files taken away before the hold ends open nothing', () => {
    vi.useFakeTimers();
    const open = vi.fn();
    const { out } = mount(() => useSpringOpen(open));
    act(() => out.current.props.onDragEnter(files));
    act(() => out.current.props.onDragLeave(files));
    act(() => {
      vi.advanceTimersByTime(HOLD * 2);
    });
    expect(open).not.toHaveBeenCalled();
    expect(out.current.props['data-spring']).toBeUndefined();
    vi.useRealTimers();
  });
});

describe('openFrom', () => {
  const run = (shown: string, bare: string, how: How) => {
    const root = initial(shown, shown);
    const acts: Action[] = [];
    const ctx = { root, agent: null, dispatch: (a: Action) => acts.push(a), nameOf: (k: string) => k, focus: () => {} };
    openFrom(ctx, { from: panes(root)[0].id, bare, how });
    return acts[0]?.type;
  };
  it('a plain click takes the shown tab; a new tab only by Cmd, or from or to a live tab', () => {
    expect(run('tasks', 'task:1', 'here')).toBe('navigate');
    expect(run('tasks', 'task:1', 'tab')).toBe('open');
    expect(run('web:https://a.b', 'task:1', 'here')).toBe('open');
    expect(run('newshell', 'task:1', 'here')).toBe('open');
    expect(run('tasks', 'screen|bob', 'here')).toBe('open');
    expect(run('tasks', 'tasks', 'here')).toBe('show');
  });
});

describe('whereTo', () => {
  it('below opens a new split under the pane; beside, the next pane or a split to the right', () => {
    const one = initial();
    const p = panes(one)[0].id;
    expect(whereTo(one, p, 'below')).toEqual({ pane: p, edge: 'down' });
    expect(whereTo(one, p, 'side')).toEqual({ pane: p, edge: 'right' });
    const two = reduce(one, { type: 'split', pane: p, edge: 'right' });
    expect(whereTo(two, p, 'side')).toEqual({ pane: panes(two)[1].id });
    const below = reduce(one, { type: 'open', opens: 'diff', title: 'Changes', to: whereTo(one, p, 'below') });
    expect(below.kind === 'split' && below.axis).toBe('y');
  });
});

describe('howIn', () => {
  it('turns a plain open inside a split view detail into a new tab and leaves every other gesture', () => {
    expect(howIn('here', { detail: true })).toBe('tab');
    expect(howIn(undefined, { detail: true })).toBe('tab');
    expect(howIn('side', { detail: true })).toBe('side');
    expect(howIn('below', { detail: true })).toBe('below');
    expect(howIn('here', { detail: false })).toBe('here');
  });
  it('keeps a plain code or diff open in the shown tab so Back returns', () => {
    expect(howIn('here', { detail: true, opens: 'code:3' })).toBe('here');
    expect(howIn('here', { detail: true, opens: 'diff' })).toBe('here');
  });
});

describe('an open while Settings covers the app', () => {
  it('leaves Settings, so the tab shows', () => {
    const opened: [string, How | undefined][] = [];
    setShownWorkspace((opens, how) => opened.push([opens, how]));
    const out = {} as { current: ReturnType<typeof useOpenable> };
    function StatusBar() {
      out.current = useOpenable('usage');
      return null;
    }
    act(() => root.render(<StatusBar />));
    openSettings({ section: 'devices' });
    act(() => out.current.onClick(mouse()));
    expect(opened).toEqual([['usage', 'here']]);
    expect(settingsOpen()).toBe(false);
  });

  it('needs no closeSettings from a caller', () => {
    for (const f of ['src/settings/Schedules.tsx', 'src/layout/Navigations.tsx'])
      expect(readFileSync(f, 'utf8')).not.toContain('closeSettings');
  });
});
