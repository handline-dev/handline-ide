// Owner's people writes: show the accepted change at once; the re-read confirms it.
import type { Person } from '@handline/client';
import { edit, type Ctx } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import type { Patch } from '#src/write-spec.ts';

const confirm: Patch['confirm'] = (d) => [qk.resource(d, 'people.list')];

const change = (c: Ctx, person: string, f: (p: Person) => Person) =>
  edit<{ people: Person[] }>({
    qc: c.qc,
    key: qk.resource(c.d, 'people.list'),
    fn: (l) => ({ ...l, people: l.people.map((p) => (p.key === person ? f(p) : p)) }),
  });

export const peopleWrites: Record<string, Patch> = {
  'person.invite': { confirm },
  'person.new_link': { confirm },
  'person.remove': {
    confirm,
    reconcile: (c, p) => change(c, (p as { person: string }).person, (x) => ({ ...x, removed: true })),
  },
  'person.set_role': {
    confirm,
    reconcile: (c, p) => {
      const { person, role } = p as { person: string; role: Person['role'] };
      change(c, person, (x) => ({ ...x, role }));
    },
  },
};
