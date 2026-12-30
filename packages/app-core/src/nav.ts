// Which agents the agent list shows, from the person's prefs. Pure.
import type { NavPrefs, Prefs } from '@handline/client';

export const DEFAULT_NAV: NavPrefs = {
  pins: [],
  unread_only: false,
  hidden: [],
  layout: 'tree',
  order: [],
  folded: [],
  workspace_order: [],
};

export const navOf = (p: Prefs | undefined): NavPrefs => ({ ...DEFAULT_NAV, ...p?.nav });

/** The list with `name` added at the end, or taken out. */
export const toggleIn = (list: readonly string[], name: string): string[] =>
  list.includes(name) ? list.filter((n) => n !== name) : [...list, name];

export const togglePin = toggleIn;

/** The pins with `name` added at the end, unless it is pinned already. */
export const addPin = (pins: readonly string[], name: string): string[] => (pins.includes(name) ? [...pins] : [...pins, name]);

/** The pins with `name` moved to `index`. */
export function movePin(pins: readonly string[], name: string, index: number): string[] {
  const rest = pins.filter((n) => n !== name);
  if (rest.length === pins.length) return [...pins];
  const at = Math.max(0, Math.min(index, rest.length));
  rest.splice(at, 0, name);
  return rest;
}

/** Agents in the person's saved `order` (nav prefs); one not in it comes after, by name. */
export function inSavedOrder<A extends { key: string; name: string }>(agents: readonly A[], order: readonly string[] = []): A[] {
  const rank = (key: string) => {
    const i = order.indexOf(key);
    return i < 0 ? Infinity : i;
  };
  return [...agents].sort((x, y) => rank(x.key) - rank(y.key) || x.name.localeCompare(y.name));
}

/** The list split for a screen: the pinned agents in pin order, and the rest as they stood. */
export function splitPinned<A extends { key: string }>(agents: readonly A[], pins: readonly string[]): { pinned: A[]; rest: A[] } {
  const pinned = agents.filter((a) => pins.includes(a.key)).sort((x, y) => pins.indexOf(x.key) - pins.indexOf(y.key));
  return { pinned, rest: agents.filter((a) => !pins.includes(a.key)) };
}
