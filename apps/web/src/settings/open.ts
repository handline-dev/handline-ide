import { createStore } from '#src/persist/store.ts';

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
  'projects',
  'devices',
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
/** Counts the openings, so one while it is open starts it again at its new target. */
const openings = createStore(0);
let target: SettingsTarget = {};
export const openSettings = (to: SettingsTarget = {}) => {
  target = to;
  openings.set(openings.get() + 1);
  open.set(true);
};
export const closeSettings = () => open.set(false);
export const settingsTarget = () => target;
export const useSettingsOpen = open.useValue;
export const settingsOpen = open.get;
export const useSettingsOpening = openings.useValue;
