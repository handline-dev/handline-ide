// The fake daemon's view preferences: one set for the founder's devices, as prefs.get and prefs.set describe.
import type { NavPrefs, NavPrefsChanges, Prefs, Timestamp, Topic } from '@handline/contract';
import { invalidParams } from '#src/errors.ts';

const LAYOUTS: NavPrefs['layout'][] = ['tree', 'flat'];
const GROUPS: NavPrefs['hidden'] = ['needs', 'working', 'waking', 'idle', 'sleeping'];
/** The kinds of For you item that can wait, as the daemon takes them. */
const LATER_KINDS = ['task', 'comment', 'machine', 'offline_device'];

/** A put-off the founder gave `at`: the item is back at `until`, or when the task `after_task` ends. */
export type PutOff = { until?: string; after_task?: number; at: Timestamp };

export interface PrefsHost {
  sessions: ReadonlyMap<string, unknown>;
  emit(topic: Topic, type: string, f: { data: Record<string, unknown> }): void;
  /** Apply a Later update and tell subscribers whose waits may have changed. */
  changeLater(update: () => void, agents?: string[]): void;
}

export class FakePrefs {
  private nav: NavPrefs = {
    pins: [],
    unread_only: false,
    hidden: [],
    layout: 'tree',
    order: [],
    folded: [],
    workspace_order: [],
    later: {},
  };
  /** When each entry of nav.later was given. */
  private given = new Map<string, Timestamp>();
  private host: PrefsHost;
  private now: () => Timestamp;

  constructor(host: PrefsHost, now: () => Timestamp) {
    this.host = host;
    this.now = now;
  }

  owns = (method: string) => method === 'prefs.get' || method === 'prefs.set';

  call(method: string, p: Record<string, unknown>, ok: (said: string) => unknown): unknown {
    if (method === 'prefs.get') return this.get();
    this.set((p.changes as { nav?: NavPrefsChanges } | undefined)?.nav);
    return ok('Saved.');
  }

  private get = (): Prefs => ({ nav: { ...this.nav } });

  /** What the founder put off, by `kind:id`. */
  putOff(key: string): PutOff | undefined {
    const at = this.given.get(key);
    return at === undefined ? undefined : { ...(this.nav.later![key] as Omit<PutOff, 'at'>), at };
  }

  /** A seed's pins. */
  pin(agents: string[]): void {
    this.store({ pins: agents });
  }

  /** A retired agent leaves the pins and the order. */
  forget(agent: string): void {
    const drop = (names: string[]) => names.filter((n) => n !== agent);
    const { pins, order } = this.nav;
    if (![pins, order].some((names) => names.includes(agent))) return;
    this.store({ pins: drop(pins), order: drop(order) });
  }

  /** Every key is checked as the contract types it; a pin or an order entry must name a known agent, once. */
  private set(nav: NavPrefsChanges | undefined): void {
    if (!nav || typeof nav !== 'object' || Array.isArray(nav)) throw invalidParams('changes.nav is required', 'changes.nav');
    const extra = Object.keys(nav).find((k) => !(k in this.nav));
    if (extra) throw invalidParams(`no pref named ${extra}`, `changes.nav.${extra}`);
    if (nav.unread_only !== undefined && typeof nav.unread_only !== 'boolean')
      throw invalidParams('unread_only is a boolean', 'changes.nav.unread_only');
    if (nav.layout !== undefined && !LAYOUTS.includes(nav.layout)) throw invalidParams(`no layout ${nav.layout}`, 'changes.nav.layout');
    if (nav.hidden?.some((g) => !GROUPS.includes(g))) throw invalidParams('hidden names an unknown group', 'changes.nav.hidden');
    for (const field of ['pins', 'order'] as const) {
      const names = nav[field] ?? [];
      if (!Array.isArray(names)) throw invalidParams(`${field} is a list of agent names`, `changes.nav.${field}`);
      if (new Set(names).size !== names.length) throw invalidParams(`${field} names an agent twice`, `changes.nav.${field}`);
      const unknown = names.find((n) => !this.host.sessions.has(n));
      if (unknown) throw invalidParams(`no agent named ${unknown}`, `changes.nav.${field}`);
    }
    const { folded } = nav;
    if (folded !== undefined && (!Array.isArray(folded) || folded.some((k) => typeof k !== 'string' || !k)))
      throw invalidParams('folded is a list of workspace keys and team:<id>', 'changes.nav.folded');
    if (folded && new Set(folded).size !== folded.length) throw invalidParams('folded names a section twice', 'changes.nav.folded');
    const { workspace_order: placed } = nav;
    if (placed !== undefined && (!Array.isArray(placed) || placed.some((k) => typeof k !== 'string' || !k)))
      throw invalidParams('workspace_order is a list of workspace keys', 'changes.nav.workspace_order');
    if (placed && new Set(placed).size !== placed.length)
      throw invalidParams('workspace_order names a workspace twice', 'changes.nav.workspace_order');
    for (const key of Object.keys(nav.later ?? {})) {
      const i = key.indexOf(':');
      if (i < 0 || !LATER_KINDS.includes(key.slice(0, i)) || i === key.length - 1)
        throw invalidParams(`later key ${key} is not kind:id of a For you item`, 'changes.nav.later');
    }
    this.store(nav);
  }

  /** The change goes to every device on the prefs topic. A put-off's time is kept in UTC, one that has passed as now: the item is back. */
  private store(nav: NavPrefsChanges): void {
    if (nav.later) this.host.changeLater(() => this.save(nav));
    else this.save(nav);
  }

  private save(nav: NavPrefsChanges): void {
    const { later, ...rest } = nav;
    const merged = { ...this.nav.later };
    const now = this.now();
    for (const [k, v] of Object.entries(later ?? {})) {
      const until = Date.parse((v as { until?: string } | null)?.until ?? '');
      if (v === null) {
        delete merged[k];
        this.given.delete(k);
      } else {
        merged[k] = Number.isNaN(until) ? v : { until: until > Date.parse(now) ? new Date(until).toISOString() : now };
        this.given.set(k, now);
      }
    }
    this.nav = { ...this.nav, ...rest, ...(later && { later: merged }) };
    this.host.emit('prefs', 'prefs.changed', { data: this.get() });
    if (later) this.host.emit('for_you', 'for_you.changed', { data: {} });
  }
}
