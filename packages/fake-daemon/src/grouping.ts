// A workspace's groups and who is in each, with the changes and the take-back the daemon makes on them, in its words
// (go/data/team/groups.go).
import type { GroupOp } from '@handline/contract';
import { refused } from '#src/errors.ts';

type Group = { name: string; place: number };
/** What a change did: each group before and after it, and each agent it moved, 0 for no group. */
export interface Touched {
  groups: { id: number; before?: Group; after?: Group }[];
  agents: { key: string; before: number; after: number }[];
}

const NONE = 'none';
const NAME_MAX = 32;
const no = (reason: string) => refused({ gate: 'state', reason });
const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();

export class Grouping {
  groups: Map<number, Group>;
  /** Each standing agent's group, 0 for none, oldest agent first. */
  private in: Map<string, number>;
  private names: Map<string, string>;
  /** Each temp's agent. */
  private temps: Map<string, string>;

  constructor(g: { groups: Map<number, Group>; in: Map<string, number>; names: Map<string, string>; temps: Map<string, string> }) {
    this.groups = g.groups;
    this.in = g.in;
    this.names = g.names;
    this.temps = g.temps;
  }

  clone = () => new Grouping({ groups: new Map(this.groups), in: new Map(this.in), names: this.names, temps: this.temps });

  private order = () => [...this.groups].sort(([a, x], [b, y]) => x.place - y.place || a - b).map(([id]) => id);
  private members = (id: number) => [...this.in].filter(([, t]) => t === id).map(([a]) => this.names.get(a) ?? a);
  private nameOf = (id: number) => this.groups.get(id)?.name ?? '';
  /** The group called `name`, letter case aside, other than `id`; 0 for none. */
  private named = (name: string, id: number) => [...this.groups].find(([t, at]) => t !== id && same(at.name, name))?.[0] ?? 0;

  /** Takes away each group with no agent left. */
  dropEmpty(): this {
    for (const id of this.groups.keys()) if (!this.members(id).length) this.groups.delete(id);
    return this;
  }
  withoutEmpty = () => this.clone().dropEmpty();

  /** Which groups `after` has no more, each gone with its last agent, but for the one `told` already. */
  gone(after: Grouping, told: number): string {
    const left = this.order().filter((id) => !after.groups.has(id) && id !== told);
    return left.map((id) => `; ${this.nameOf(id)} went with its last agent`).join('');
  }

  diff(after: Grouping): Touched {
    const ids = [...new Set([...this.groups.keys(), ...after.groups.keys()])].sort((a, b) => a - b);
    const groups = ids.map((id) => ({ id, before: this.groups.get(id), after: after.groups.get(id) }));
    const agents = [...this.in].map(([key, before]) => ({ key, before, after: after.in.get(key) ?? 0 }));
    return {
      groups: groups.filter(({ before: b, after: a }) => b?.name !== a?.name || b?.place !== a?.place),
      agents: agents.filter((a) => a.before !== a.after),
    };
  }

  private newName(raw: string | undefined, id: number): string {
    const name = (raw ?? '').split(/\s+/).filter(Boolean).join(' ');
    const n = [...name].length;
    if (n === 0 || n > NAME_MAX || /\p{C}/u.test(name)) throw no(`a group's name is 1 to ${NAME_MAX} letters`);
    if (same(name, NONE)) throw no(`"${name}" is the word for no group: choose another name`);
    const twin = this.named(name, id);
    if (twin) throw no(`there is a group ${this.nameOf(twin)} already`);
    return name;
  }

  /** The agent a change names: one of this workspace, and no temp. */
  private agent(key: string): string {
    if (this.in.has(key)) return key;
    const name = this.names.get(key) ?? key;
    const of = this.temps.get(key);
    if (of) throw no(`${name} goes with ${this.names.get(of) ?? of}, which it was lent from: move that one`);
    throw no(`${name} is no agent of this workspace`);
  }

  private has(id: number): Group {
    const at = this.groups.get(id);
    if (!at) throw no(`no group ${id} in this workspace`);
    return at;
  }

  /** Makes `op` and says it in words; `next` numbers a new group. */
  apply(op: GroupOp, next: () => number): string {
    const id = Number(op.group ?? 0);
    switch (op.op) {
      case 'make':
        return this.make(op, next);
      case 'move':
        return this.move(this.agent(op.agent ?? ''), id);
      case 'rename': {
        const at = this.has(id);
        const name = this.newName(op.name, id);
        if (at.name === name) return `the group is called ${name}`;
        this.groups.set(id, { ...at, name });
        return `renamed ${at.name} to ${name}`;
      }
      case 'remove': {
        const what = `removed ${this.has(id).name} (${this.members(id).join(', ')})`;
        this.groups.delete(id);
        for (const [a, t] of this.in) if (t === id) this.in.set(a, 0);
        return what;
      }
      case 'reorder':
        return this.reorder(op.groups ?? []);
    }
  }

  private make(op: GroupOp, next: () => number): string {
    const name = this.newName(op.name, 0);
    if (!op.agents?.length) throw no('a group is made with its first agent');
    const agents = op.agents.map((a) => this.agent(a));
    const id = next();
    this.groups.set(id, { name, place: Math.max(0, ...[...this.groups.values()].map((t) => t.place)) + 1 });
    for (const a of agents) this.in.set(a, id);
    return `made ${name} with ${this.members(id).join(', ')}`;
  }

  private move(a: string, to: number): string {
    if (to) this.has(to);
    const name = this.names.get(a) ?? a;
    const from = this.in.get(a) ?? 0;
    this.in.set(a, to);
    if (from === to) return to ? `${name} is in ${this.nameOf(to)}` : `${name} is in no group`;
    if (!to) return `moved ${name} out of ${this.nameOf(from)}`;
    return from ? `moved ${name} from ${this.nameOf(from)} to ${this.nameOf(to)}` : `moved ${name} to ${this.nameOf(to)}`;
  }

  private reorder(ids: number[]): string {
    const was = this.order();
    if (ids.length !== was.length || was.some((id) => !ids.includes(id)))
      throw no('a new order names each group of the workspace once: they changed since, read them again');
    if (ids.every((id, i) => id === was[i])) return 'the groups are in that order';
    ids.forEach((id, i) => this.groups.set(id, { ...this.has(id), place: i + 1 }));
    return `ordered the groups ${ids.map(this.nameOf).join(', ')}`;
  }

  /** Puts each thing `t` touched back, or says why it cannot be: only what `t` itself changed has to stand as `t` left it. */
  takeBack(t: Touched): string {
    for (const x of t.groups) {
      const why = this.groupBack(x);
      if (why) return why;
    }
    for (const { key, before, after } of t.agents) {
      if (!this.in.has(key)) continue; // retired since
      const name = this.names.get(key) ?? key;
      if (this.in.get(key) !== after) return `${name} was moved since`;
      if (before && !this.groups.has(before)) return `the group ${name} was in is gone since`;
      this.in.set(key, before);
    }
    for (const { id, before, after } of t.groups) {
      const left = this.members(id).length;
      if (!before && left) return `another agent joined ${after?.name} since`;
      if (!after && !left) return `no agent of ${before?.name} is left`;
    }
    this.dropEmpty();
    return '';
  }

  private groupBack({ id, before, after }: Touched['groups'][number]): string {
    const now = this.groups.get(id);
    const taken = (name: string) => {
      const twin = this.named(name, id);
      return twin ? `there is another group ${this.nameOf(twin)} now` : '';
    };
    if (!after) {
      if (!before) return '';
      const why = taken(before.name);
      if (!why) this.groups.set(id, before);
      return why;
    }
    if (!now) return `${after.name} is gone since`;
    const renamed = now.name !== after.name ? `${after.name} was renamed since` : '';
    if (!before) {
      if (!renamed) this.groups.delete(id);
      return renamed;
    }
    const back = { ...now };
    if (before.name !== after.name) {
      const why = renamed || taken(before.name);
      if (why) return why;
      back.name = before.name;
    }
    if (before.place !== after.place) {
      if (now.place !== after.place) return 'the groups were ordered again since';
      back.place = before.place;
    }
    this.groups.set(id, back);
    return '';
  }
}
