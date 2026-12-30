// A machine's Share this Mac (whether it keeps the team's data and takes other people's work), set by its own person only, off by default.
// It takes effect once an owner approved it. The main computer's is not turned off while its person may make another shared device of theirs main.
import { METHODS, type Device, type Methods, type Timestamp } from '@handline/contract';
import { mayCall } from '#src/core.ts';
import type { Asker } from '#src/devicemay.ts';
import { badRequest, Failure, refused } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';

type Item = Methods['settings.list']['result']['settings'][number];

export const SHARE_CHOICES = ['off', 'team', 'people'] as const;
export type Share = (typeof SHARE_CHOICES)[number];
type Kept<T> = { value: T; by: string; at: number };
type Asked = NonNullable<Device['share_approval']>;

export class FakeShare {
  private shares = new Map<string, Kept<Share>>();
  private withs = new Map<string, Kept<string[]>>();
  private asked = new Map<string, Asked>();
  private personOf: (node: string) => string | undefined;
  private now: () => Timestamp;

  /** personOf is the person whose machine node is, undefined for no machine of the cluster. */
  constructor(personOf: (node: string) => string | undefined, now: () => Timestamp) {
    this.personOf = personOf;
    this.now = now;
  }

  private main = (node: string): boolean => ['', 'local', 'm-fake'].includes(node);
  private defaultOf = (): Share => 'off';

  /** What node shares in force: its own value once approved, off until then. */
  mode(node: string): Share {
    return this.asked.get(node)?.state === 'approved' ? (this.shares.get(node)?.value ?? this.defaultOf()) : 'off';
  }

  /** The device row's share_approval for node. */
  rowOf(node: string | undefined): Pick<Device, 'share_approval'> {
    return node ? { share_approval: this.asked.get(node) ?? null } : {};
  }

  /** The device id's row, with what rowOf says of the machine it lends. */
  rowFor(devices: { id: string }[], lent: Map<string, { node: string }>, id: string): Record<string, unknown> {
    return { ...devices.find((d) => d.id === id), ...this.rowOf(lent.get(id)?.node) };
  }

  /** The nodes whose ask waits for an owner, the oldest first, each with who asked and when. */
  waiting(): [string, Asked][] {
    return [...this.asked].filter(([, a]) => a.state === 'waiting').sort(([, a], [, b]) => a.at.localeCompare(b.at));
  }

  /** An owner answers node's ask (device.share_decide, and a seed's); a refusal puts its Share back to off. */
  decide(node: string, approve: boolean, by: string): void {
    const ask = this.asked.get(node);
    if (!ask) throw refused({ gate: 'share', reason: 'it asks for no approval: its Share is turned on there first' });
    const state = approve ? 'approved' : 'refused';
    if (ask.state !== 'waiting') throw refused({ gate: 'settled', reason: `Already ${ask.state}` });
    this.asked.set(node, { state, by, at: this.now() });
    if (!approve) this.shares.set(node, { value: 'off', by, at: Math.floor(Date.parse(this.now()) / 1000) });
  }

  /** The old main computer's Share written off by the one that took over, its approval ended with it. */
  stop(node: string, by: string): void {
    this.shares.set(node, { value: 'off', by, at: Math.floor(Date.parse(this.now()) / 1000) });
    this.asked.delete(node);
  }

  /** Whether node shares with nobody: placement leaves it out, its own person's work too. */
  off(node: string): boolean {
    return (this.shares.get(node)?.value ?? this.defaultOf()) === 'off';
  }

  /** Whether node's Share lets person's work run there: its own person always, everyone for team, the named people for people (go: Share.Allows). */
  allows(node: string, person: string): boolean {
    if (person === this.personOf(node)) return true;
    const mode = this.mode(node);
    return mode === 'team' || (mode === 'people' && (this.withs.get(node)?.value ?? []).includes(person));
  }

  /** Whether node's Share would let person's work run there were it mode (and, for people, with the people named): `allows` for a Share not yet written. */
  allowsUnder(node: string, person: string, under: { mode: Share; with: string[] }): boolean {
    return person === this.personOf(node) || under.mode === 'team' || (under.mode === 'people' && under.with.includes(person));
  }

  /** settings.list's share or share_with row at node: its own value, else its person's default, and who set it. */
  row(r: Item, node: string): Item {
    if (r.key === 'share_with') {
      const own = this.withs.get(node);
      const value = own?.value ?? [];
      return { ...r, value, default: [], differs: value.length > 0, changed_by: own?.by ?? null, changed_at: own?.at ?? null };
    }
    const def = this.defaultOf();
    const own = this.shares.get(node);
    const value = own?.value ?? def;
    return { ...r, value, default: def, differs: value !== def, changed_by: own?.by ?? null, changed_at: own?.at ?? null };
  }

  /** setting.set of share or share_with at node by a caller (a person's key alone is an owner), null a reset; refused (gate person) for another person's machine. */
  set(of: { key: 'share' | 'share_with'; node: string }, value: unknown, by: string | Asker): string {
    const { key, node } = of;
    const { person, role } = typeof by === 'string' ? { person: by, role: 'owner' as const } : by;
    const whose = this.personOf(node);
    if (whose === undefined) throw new Failure('not_found', `no such device: ${node}`, { what: 'device' });
    const off = key === 'share' && (value === null || value === 'off');
    const mayMove = mayCall(role, METHODS['device.make_master'].role);
    const movable = ([n, a]: [string, Asked]) => mayMove && !this.main(n) && a.state === 'approved' && this.personOf(n) === person;
    // Before the person check, as the live daemon has it: another owner with a device to move the data to is told of the main computer.
    if (off && this.main(node) && [...this.asked].some(movable))
      throw refused({ gate: 'share', reason: 'this is the main computer: make another shared device the main one first' });
    if (whose !== person) throw refused({ gate: 'person', reason: 'only the person whose device it is sets it' });
    const at = Math.floor(Date.parse(this.now()) / 1000);
    if (key === 'share_with') {
      if (value !== null && !(Array.isArray(value) && value.every((k) => typeof k === 'string' && /^p\d+$/.test(k))))
        throw badRequest('share_with is a list of person keys', 'value');
      if (value === null) this.withs.delete(node);
      else this.withs.set(node, { value: value as string[], by: person, at });
      return `shares with ${value === null ? 0 : (value as string[]).length} named people`;
    }
    if (value !== null && !SHARE_CHOICES.includes(value as Share))
      throw badRequest("share is off, team or people; reset it for its person's default", 'value');
    if (value !== null && value === (this.shares.get(node)?.value ?? this.defaultOf())) return 'share is so already';
    if (value === null) this.shares.delete(node);
    else this.shares.set(node, { value: value as Share, by: person, at });
    if (off) this.asked.delete(node);
    else if (this.asked.get(node)?.state !== 'approved')
      this.asked.set(node, { state: person === OWNER ? 'approved' : 'waiting', by: person, at: this.now() });
    return value === null
      ? 'share back to its default'
      : `shares ${{ off: 'with nobody', team: 'with the team', people: 'with the people it names' }[value as Share]}`;
  }
}
