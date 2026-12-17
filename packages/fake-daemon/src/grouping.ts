// A workspace's teams and who is in each, with the changes and the take-back the daemon makes on them, in its words
// (go/data/team/groups.go).
import type { TeamOp } from '@handline/contract';
import { refused } from '#src/errors.ts';

type Team = { name: string; place: number };
/** What a change did: each team before and after it, and each agent it moved, 0 for no team. */
export interface Touched {
  teams: { id: number; before?: Team; after?: Team }[];
  agents: { key: string; before: number; after: number }[];
}

const NONE = 'none';
const NAME_MAX = 32;
const no = (reason: string) => refused({ gate: 'state', reason });
const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();

export class Grouping {
  teams: Map<number, Team>;
  /** Each standing agent's team, 0 for none, oldest agent first. */
  private in: Map<string, number>;
  private names: Map<string, string>;
  /** Each temp's agent. */
  private temps: Map<string, string>;

  constructor(g: { teams: Map<number, Team>; in: Map<string, number>; names: Map<string, string>; temps: Map<string, string> }) {
    this.teams = g.teams;
    this.in = g.in;
    this.names = g.names;
    this.temps = g.temps;
  }

  clone = () => new Grouping({ teams: new Map(this.teams), in: new Map(this.in), names: this.names, temps: this.temps });

  private order = () => [...this.teams].sort(([a, x], [b, y]) => x.place - y.place || a - b).map(([id]) => id);
  private members = (id: number) => [...this.in].filter(([, t]) => t === id).map(([a]) => this.names.get(a) ?? a);
  private nameOf = (id: number) => this.teams.get(id)?.name ?? '';
  /** The team called `name`, letter case aside, other than `id`; 0 for none. */
  private named = (name: string, id: number) => [...this.teams].find(([t, at]) => t !== id && same(at.name, name))?.[0] ?? 0;

  /** Takes away each team with no agent left. */
  dropEmpty(): this {
    for (const id of this.teams.keys()) if (!this.members(id).length) this.teams.delete(id);
    return this;
  }
  withoutEmpty = () => this.clone().dropEmpty();

  /** Which teams `after` has no more, each gone with its last agent, but for the one `told` already. */
  gone(after: Grouping, told: number): string {
    const left = this.order().filter((id) => !after.teams.has(id) && id !== told);
    return left.map((id) => `; ${this.nameOf(id)} went with its last agent`).join('');
  }

  diff(after: Grouping): Touched {
    const ids = [...new Set([...this.teams.keys(), ...after.teams.keys()])].sort((a, b) => a - b);
    const teams = ids.map((id) => ({ id, before: this.teams.get(id), after: after.teams.get(id) }));
    const agents = [...this.in].map(([key, before]) => ({ key, before, after: after.in.get(key) ?? 0 }));
    return {
      teams: teams.filter(({ before: b, after: a }) => b?.name !== a?.name || b?.place !== a?.place),
      agents: agents.filter((a) => a.before !== a.after),
    };
  }

  private newName(raw: string | undefined, id: number): string {
    const name = (raw ?? '').split(/\s+/).filter(Boolean).join(' ');
    const n = [...name].length;
    if (n === 0 || n > NAME_MAX || /\p{C}/u.test(name)) throw no(`a team's name is 1 to ${NAME_MAX} letters`);
    if (same(name, NONE)) throw no(`"${name}" is the word for no team: choose another name`);
    const twin = this.named(name, id);
    if (twin) throw no(`there is a team ${this.nameOf(twin)} already`);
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

  private has(id: number): Team {
    const at = this.teams.get(id);
    if (!at) throw no(`no team ${id} in this workspace`);
    return at;
  }

  /** Makes `op` and says it in words; `next` numbers a new team. */
  apply(op: TeamOp, next: () => number): string {
    const id = Number(op.team ?? 0);
    switch (op.op) {
      case 'make':
        return this.make(op, next);
      case 'move':
        return this.move(this.agent(op.agent ?? ''), id);
      case 'rename': {
        const at = this.has(id);
        const name = this.newName(op.name, id);
        if (at.name === name) return `the team is called ${name}`;
        this.teams.set(id, { ...at, name });
        return `renamed ${at.name} to ${name}`;
      }
      case 'remove': {
        const what = `removed ${this.has(id).name} (${this.members(id).join(', ')})`;
        this.teams.delete(id);
        for (const [a, t] of this.in) if (t === id) this.in.set(a, 0);
        return what;
      }
      case 'reorder':
        return this.reorder(op.teams ?? []);
    }
  }

  private make(op: TeamOp, next: () => number): string {
    const name = this.newName(op.name, 0);
    if (!op.agents?.length) throw no('a team is made with its first agent');
    const agents = op.agents.map((a) => this.agent(a));
    const id = next();
    this.teams.set(id, { name, place: Math.max(0, ...[...this.teams.values()].map((t) => t.place)) + 1 });
    for (const a of agents) this.in.set(a, id);
    return `made ${name} with ${this.members(id).join(', ')}`;
  }

  private move(a: string, to: number): string {
    if (to) this.has(to);
    const name = this.names.get(a) ?? a;
    const from = this.in.get(a) ?? 0;
    this.in.set(a, to);
    if (from === to) return to ? `${name} is in ${this.nameOf(to)}` : `${name} is in no team`;
    if (!to) return `moved ${name} out of ${this.nameOf(from)}`;
    return from ? `moved ${name} from ${this.nameOf(from)} to ${this.nameOf(to)}` : `moved ${name} to ${this.nameOf(to)}`;
  }

  private reorder(ids: number[]): string {
    const was = this.order();
    if (ids.length !== was.length || was.some((id) => !ids.includes(id)))
      throw no('a new order names each team of the workspace once: they changed since, read them again');
    if (ids.every((id, i) => id === was[i])) return 'the teams are in that order';
    ids.forEach((id, i) => this.teams.set(id, { ...this.has(id), place: i + 1 }));
    return `ordered the teams ${ids.map(this.nameOf).join(', ')}`;
  }

  /** Puts each thing `t` touched back, or says why it cannot be: only what `t` itself changed has to stand as `t` left it. */
  takeBack(t: Touched): string {
    for (const x of t.teams) {
      const why = this.teamBack(x);
      if (why) return why;
    }
    for (const { key, before, after } of t.agents) {
      if (!this.in.has(key)) continue; // retired since
      const name = this.names.get(key) ?? key;
      if (this.in.get(key) !== after) return `${name} was moved since`;
      if (before && !this.teams.has(before)) return `the team ${name} was in is gone since`;
      this.in.set(key, before);
    }
    for (const { id, before, after } of t.teams) {
      const left = this.members(id).length;
      if (!before && left) return `another agent joined ${after?.name} since`;
      if (!after && !left) return `no agent of ${before?.name} is left`;
    }
    this.dropEmpty();
    return '';
  }

  private teamBack({ id, before, after }: Touched['teams'][number]): string {
    const now = this.teams.get(id);
    const taken = (name: string) => {
      const twin = this.named(name, id);
      return twin ? `there is another team ${this.nameOf(twin)} now` : '';
    };
    if (!after) {
      if (!before) return '';
      const why = taken(before.name);
      if (!why) this.teams.set(id, before);
      return why;
    }
    if (!now) return `${after.name} is gone since`;
    const renamed = now.name !== after.name ? `${after.name} was renamed since` : '';
    if (!before) {
      if (!renamed) this.teams.delete(id);
      return renamed;
    }
    const back = { ...now };
    if (before.name !== after.name) {
      const why = renamed || taken(before.name);
      if (why) return why;
      back.name = before.name;
    }
    if (before.place !== after.place) {
      if (now.place !== after.place) return 'the teams were ordered again since';
      back.place = before.place;
    }
    this.teams.set(id, back);
    return '';
  }
}
