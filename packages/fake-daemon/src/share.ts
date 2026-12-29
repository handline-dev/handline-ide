// A machine's Share this Mac (whether it takes other people's work), as the live daemon keeps it on the node row: set by that machine's
// own person only, off by default; share_with names the people under `people`.
import type { Methods, Timestamp } from '@handline/contract';
import { badRequest, Failure, refused } from '#src/errors.ts';

type Item = Methods['settings.list']['result']['settings'][number];

export const SHARE_CHOICES = ['off', 'team', 'people'] as const;
export type Share = (typeof SHARE_CHOICES)[number];
type Kept<T> = { value: T; by: string; at: number };

export class FakeShare {
  private shares = new Map<string, Kept<Share>>();
  private withs = new Map<string, Kept<string[]>>();
  private personOf: (node: string) => string | undefined;
  private now: () => Timestamp;

  /** personOf is the person whose machine node is, undefined for no machine of the cluster. */
  constructor(personOf: (node: string) => string | undefined, now: () => Timestamp) {
    this.personOf = personOf;
    this.now = now;
  }

  private defaultOf = (): Share => 'off';

  /** Whether node shares with nobody: placement leaves it out, its own person's work too. */
  off(node: string): boolean {
    return (this.shares.get(node)?.value ?? this.defaultOf()) === 'off';
  }

  /** Whether node's Share lets person's work run there: its own person always, everyone for team, the named people for people (go: Share.Allows). */
  allows(node: string, person: string): boolean {
    if (person === this.personOf(node)) return true;
    const mode = this.shares.get(node)?.value ?? this.defaultOf();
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

  /** setting.set of share or share_with at node by person, null a reset; refused (gate person) for another person's machine. */
  set(of: { key: 'share' | 'share_with'; node: string }, value: unknown, person: string): string {
    const { key, node } = of;
    const whose = this.personOf(node);
    if (whose === undefined) throw new Failure('not_found', `no such device: ${node}`, { what: 'device' });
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
    if (value === null) this.shares.delete(node);
    else if (value === (this.shares.get(node)?.value ?? this.defaultOf())) return 'share is so already';
    else this.shares.set(node, { value: value as Share, by: person, at });
    return value === null
      ? 'share back to its default'
      : `shares ${{ off: 'with nobody', team: 'with the team', people: 'with the people it names' }[value as Share]}`;
  }
}
