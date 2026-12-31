import { createStore } from '#src/persist/store.ts';
import { leaving } from '#src/ui/leave.ts';

/** Where Settings opens: a section, and in it one account, agent or device. Without it, the section it was last on. */
export const SECTIONS = [
  'general',
  'onboarding',
  'accounts',
  'agents',
  'schedules',
  'tools',
  'captures',
  'notifications',
  'permissions',
  'devices',
  'data',
  'account',
  'people',
  'workspace',
  'agent',
] as const;
export type Section = (typeof SECTIONS)[number];
export const isSection = (s: unknown): s is Section => SECTIONS.some((x) => x === s);
/** `cluster`: whose settings, '' (this Mac's) when left out. */
/** `workspace`: the workspace a 'workspace' section shows; `setting`: a registry key to scroll to and light. */
export type SettingsTarget = {
  section?: Section;
  account?: string;
  device?: string;
  cluster?: string;
  workspace?: string;
  /** The agent an 'agent' section shows, under `workspace`. */
  agent?: string;
  setting?: string;
};

/** Whether Settings covers the app: opened from the sidebar or a link, closed by its X or Escape. */
const open = createStore(false);
/** Where it was last opened and a count of the openings, so one while it is open goes to its new target; `first`: the count it came up at. */
const openings = createStore<{ to: SettingsTarget; n: number; first: number }>({ to: {}, n: 0, first: 0 });
export const openSettings = (to: SettingsTarget = {}) => {
  leaving();
  const { n, first } = openings.get();
  openings.set({ to, n: n + 1, first: open.get() ? first : n + 1 });
  open.set(true);
};
export const closeSettings = () => open.set(false);
export const useSettingsOpen = open.useValue;
export const settingsOpen = open.get;
export const useSettingsOpening = openings.useValue;

/** Settings in a town window, one per cluster ('' this Mac's): where its tab opens next, and a count of the openings, so one while it
 *  shows goes there. The window takes the target once; opened again without one, it shows the section it was last on. */
type Aim = { to: SettingsTarget; n: number };
const NO_AIM: Aim = { to: {}, n: 0 };
const windowAims = createStore<Record<string, Aim>>({});
export const aimSettingsWindow = (cluster: string, to: SettingsTarget) => {
  const all = windowAims.get();
  windowAims.set({ ...all, [cluster]: { to: { ...to, cluster }, n: (all[cluster]?.n ?? 0) + 1 } });
};
export const useSettingsWindowAim = (cluster: string) => windowAims.useValue()[cluster] ?? NO_AIM;
export const settingsWindowTaken = (cluster: string) => {
  const all = windowAims.get();
  windowAims.set({ ...all, [cluster]: { ...(all[cluster] ?? NO_AIM), to: {} } });
};
