// A machine's lend (when it takes heavy runs from the main machine), as the live daemon keeps it on the node row: set by that machine's
// own person only, idle by default on the owner's machine and never on another person's.
import type { Methods, Timestamp } from '@handline/contract';
import { badRequest, Failure, refused } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';

type Item = Methods['settings.list']['result']['settings'][number];

export const LEND_CHOICES = ['idle', 'always', 'never'] as const;
type Lend = (typeof LEND_CHOICES)[number];

export class FakeLend {
  private kept = new Map<string, { value: Lend; by: string; at: number }>();
  private personOf: (node: string) => string | undefined;
  private now: () => Timestamp;

  /** personOf is the person whose machine node is, undefined for no machine of the cluster. */
  constructor(personOf: (node: string) => string | undefined, now: () => Timestamp) {
    this.personOf = personOf;
    this.now = now;
  }

  private defaultOf = (node: string): Lend => (this.personOf(node) === OWNER ? 'idle' : 'never');

  /** settings.list's lend row at node: its own value, else its person's default, and who set it. */
  row(r: Item, node: string): Item {
    const def = this.defaultOf(node);
    const own = this.kept.get(node);
    const value = own?.value ?? def;
    return { ...r, value, default: def, differs: value !== def, changed_by: own?.by ?? null, changed_at: own?.at ?? null };
  }

  /** setting.set of lend at node by person, null a reset; refused (gate person) for another person's machine. */
  set(node: string, value: unknown, person: string): string {
    const whose = this.personOf(node);
    if (whose === undefined) throw new Failure('not_found', `no such device: ${node}`, { what: 'device' });
    if (whose !== person) throw refused({ gate: 'person', reason: 'only the person whose device it is sets it' });
    if (value !== null && !LEND_CHOICES.includes(value as Lend))
      throw badRequest("lend is idle, always or never; reset it for its person's default", 'value');
    if (value === null) this.kept.delete(node);
    else if (value === (this.kept.get(node)?.value ?? this.defaultOf(node))) return 'lend is so already';
    else this.kept.set(node, { value: value as Lend, by: person, at: Math.floor(Date.parse(this.now()) / 1000) });
    return value === null ? 'lend back to its default' : `lends ${value === 'idle' ? 'while idle' : value}`;
  }
}
