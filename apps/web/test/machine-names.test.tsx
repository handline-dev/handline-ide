import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';

const state = vi.hoisted(() => ({ load: undefined as Record<string, unknown> | undefined }));
const names: Record<string, string> = { 'a-7': 'web-settings', 'a-9': 'lander', 'a-2': 'architect' };
const run = {
  name: 'ios-build',
  scope: 'w1',
  cmds: ['xcodebuild'],
  at_once: 1,
  why: '',
  set_by: 'a-2',
  held: [{ agent: 'a-9', since: new Date().toISOString(), hold: false }],
  waiting: [{ agent: 'a-2', since: new Date().toISOString(), position: 1 }],
};
vi.mock('@handline/app-data', () => ({
  useNameOf: () => (k: string) => names[k] ?? k,
  useDirectory: () => ({
    agents: [{ key: 'a-7', name: 'web-settings', workspace: 'w1' }],
    people: [],
    workspaces: [{ key: 'w1', name: 'handline', machine: 'n-1' }],
  }),
  useWrite: () => ({ mutate: vi.fn() }),
  classify: (e: unknown) => e,
  sentence: String,
  useRead: (m: string) =>
    m === 'run.list' ? { data: { runs: [run], presets: [] } } : { data: { workspaces: [{ key: 'w1', name: 'handline' }], nodes: [] } },
}));
vi.mock('#src/settings/data/service.ts', () => ({ useService: () => null }));
vi.mock('#src/settings/data/load.ts', () => ({ LOAD_EVERY_MS: 5000, useLoad: () => state.load }));
vi.mock('#src/settings/data/machine.ts', () => ({
  useMachine: () => ({
    resources: null,
    agents: [{ name: 'a-7', cpu_pct: 12, rss_bytes: 1e8 }],
    pending: null,
    stop: vi.fn(),
    setAwake: vi.fn(),
    awake: 'off',
    awakeChoices: ['off', 'on', 'working'],
    awakeLabel: 'Keep awake',
    record: false,
  }),
}));
import { MachineSections } from '#src/settings/MachineSections.tsx';
import type { DeviceRow, useDevices } from '#src/settings/data/devices.ts';

const NODE = { id: 'n-1', agents: { working: 1, total: 1, keys: ['a-7'] }, cpu_pct: 40, mem_pct: 50, cores: 10, ram_total: 32 * 2 ** 30 };
const ROW = { node: NODE, may: [] } as unknown as DeviceRow;
let root: Root;
afterEach(() => act(() => root.unmount()));

describe("Settings > Devices, the master's own Mac", () => {
  it("names the running agents and a shared run's holders and waiters, not their keys, and its workspace by name", async () => {
    const el = document.createElement('div');
    document.body.append(el);
    root = createRoot(el);
    await act(async () => root.render(<MachineSections row={ROW} q={{} as ReturnType<typeof useDevices>} />));
    const text = el.textContent ?? '';
    for (const word of ['web-settings', 'lander', 'architect']) expect(text).toContain(word);
    for (const key of ['a-7', 'a-9', 'a-2']) expect(text).not.toContain(key);
    expect(text).toContain('handline');
    expect(text).not.toContain('w1');
    expect(el.querySelector('[aria-label="Stop handline/web-settings"]')).not.toBeNull();
  });

  it("shows the machine's own memory and CPU, not the processes' summed sizes, which pass the machine's RAM", async () => {
    const part = { cpu_pct: 0, rss_bytes: 0, processes: 0, top: [] };
    // 45 GB of summed process sizes on a 32 GB machine, and 102% of its cores.
    state.load = {
      total: { cpu_pct: 102, rss_bytes: 45 * 2 ** 30 },
      ramTotal: 32 * 2 ** 30,
      agents: new Map(),
      processes: [],
      handline: part,
      other: part,
    };
    const el = document.createElement('div');
    document.body.append(el);
    root = createRoot(el);
    await act(async () => root.render(<MachineSections row={ROW} q={{} as ReturnType<typeof useDevices>} />));
    state.load = undefined;
    expect(el.querySelector('[data-resource="Memory"]')?.textContent).toContain('50%');
    expect(el.querySelector('[data-resource="CPU"]')?.textContent).toContain('40%');
    expect(el.querySelector('[data-resource="Memory"]')?.textContent).not.toContain('140%');
  });
});
