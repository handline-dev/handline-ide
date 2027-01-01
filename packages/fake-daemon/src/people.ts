// The fake's people: the owner first, people an owner invites by a link, their roles, a person's own
// name, handle and look, and removing one, as the daemon answers people.list and person.*.
import { createHash } from 'node:crypto';
import { LOOKS, type Person } from '@handline/contract';
import type { Conn } from '#src/conn.ts';
import { badRequest, Failure, invalidParams, refused, settledGone } from '#src/errors.ts';
import { PERSON_LOOK_RULE, personLookIn } from '#src/looks.ts';
import { OWNER, PEOPLE } from '#src/names.ts';
import { EMAIL } from '#src/signin.ts';

const INVITE_DAYS = 7;

/** The handle a name makes: its ASCII letters and digits, else person; a number on a clash. */
function handleOf(name: string, taken: Set<string>): string {
  const base = name.toLowerCase().replace(/[^a-z0-9]/g, '') || 'person';
  let h = base;
  for (let n = 2; taken.has(h); n++) h = `${base}${n}`;
  return h;
}

const joinHandleBase = (text: string) =>
  text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^[0-9-]+/, '')
    .slice(0, 32)
    .replace(/-+$/, '');

export class FakePeople {
  private people: Person[] = PEOPLE.map((p) => ({ ...p }));
  private next = 2;
  private accounts = new Map<string, NonNullable<Person['account']>>(); // the owner's sign-in is the main's

  /** The invited people no link could be made for; their invited_until is when they were added. */
  private unmade = new Set<string>();

  /** The office each connection of the owner's told last (presence.office), newest last; null for none. */
  private offices = new Map<Conn, string | null>();

  private readonly signedIn: () => boolean;
  private readonly now: () => Date;
  private readonly changed: () => void;

  constructor(signedIn: () => boolean, now: () => Date, changed = () => {}) {
    this.signedIn = signedIn;
    this.now = now;
    this.changed = changed;
  }

  list = (): { people: Person[] } => ({ people: [...this.people] });

  /** people.list as caller reads it: a person's own account on their own row, every one to an owner. A restricted device using the
   * owner's key sees no accounts. Every other present person's row carries the tasks that wait between them and the caller. */
  listFor(
    caller: string,
    role: string,
    per: { waits?: (other: string) => NonNullable<Person['waits']>; tools?: (person: string) => string[] } = {},
  ): { people: Person[] } {
    return {
      people: this.people.map(({ invite_link, ...p }) => {
        const account = this.accountOf(p.key);
        if (p.removed) return p;
        p.join_state =
          p.invited_until === null
            ? 'joined'
            : this.unmade.has(p.key)
              ? 'failed'
              : account
                ? 'accepted'
                : new Date(p.invited_until).getTime() <= this.now().getTime()
                  ? 'expired'
                  : 'invited';
        if (account && (role === 'owner' || (p.key === caller && caller !== OWNER))) p.account = account;
        if (per.tools) p.tools = per.tools(p.key);
        if (per.waits && p.key !== caller) p.waits = per.waits(p.key);
        return p.join_state === 'invited' && role === 'owner' && invite_link ? { ...p, invite_link } : p;
      }),
    };
  }

  accountOf(key: string): Person['account'] {
    if (key !== OWNER) return this.accounts.get(key);
    return this.signedIn() ? { email: EMAIL, provider: 'google' } : undefined;
  }

  loginOwnerOf(key: string): string {
    const email = this.accountOf(key)?.email.trim().toLowerCase();
    return email ? createHash('sha256').update(email).digest('hex') : '';
  }

  /** Record browser acceptance while leaving the person's first device to join. */
  acceptInvite(key: string, account: NonNullable<Person['account']>, providerName = ''): void {
    const person = this.openInvite(key);
    const name = [...providerName.replace(/[\r\n\t]+/g, ' ').trim()].slice(0, 64).join('').trim();
    if (name && !person.handle) {
      person.display_name = name;
      person.handle = this.joinHandle(name, account.email);
    }
    this.accounts.set(key, { email: account.email, provider: account.provider });
    delete person.invite_link;
    this.changed();
  }

  invitedPerson(key: string): Person | undefined {
    return this.signedIn() && this.accounts.has(key) ? this.find(key) : undefined;
  }

  prepareJoin(person: Person, params: Record<string, unknown>): () => string {
    const current = person.handle;
    if (current && person.invited_until === null) return () => current;
    const usesSubmittedName = !current || params.kind === 'ios';
    const submittedName = typeof params.name === 'string' ? params.name.trim() : '';
    if (usesSubmittedName && (!submittedName || [...submittedName].length > 64 || /[\r\n\t]/.test(submittedName)))
      throw invalidParams("name is the person's name: one line of 1 to 64 characters", 'name');
    const name = usesSubmittedName ? submittedName : person.display_name;
    const lookText = params.look;
    const look =
      lookText === undefined || lookText === ''
        ? LOOKS.people[Math.floor(Math.random() * LOOKS.people.length)]
        : typeof lookText === 'string' && personLookIn(lookText);
    if (!look) throw invalidParams(PERSON_LOOK_RULE, 'look');
    const email = (typeof params.email === 'string' && params.email) || this.accountOf(person.key)?.email || '';
    const handle = usesSubmittedName ? this.joinHandle(name, email, current) : current;
    return () => {
      Object.assign(person, { display_name: name, handle, look: person.look ?? { ...look }, invited_at: null, invited_until: null });
      delete person.invite_link;
      this.changed();
      return handle;
    };
  }

  private joinHandle(name: string, email: string, current?: string | null): string {
    const base = joinHandleBase(name) || joinHandleBase(email.split('@')[0]) || 'person';
    if (current === base) return current;
    const stem = current?.match(/^(?<stem>.+)-[0-9]+$/)?.groups?.stem;
    if (current && stem && (stem === base || (current.length >= 31 && stem.length < base.length && base.startsWith(stem)))) return current;
    const handles = this.handles();
    let handle = base;
    for (let number = 2; handles.has(handle); number++) {
      const suffix = `-${number}`;
      handle = base.slice(0, 32 - suffix.length).replace(/-+$/, '') + suffix;
    }
    return handle;
  }

  private openInvite(key: string): Person {
    const person = this.find(key);
    if (!person?.invited_until || this.accounts.has(key))
      throw refused({ gate: 'invite', reason: 'this invite has already been accepted or cancelled' });
    return person;
  }

  private checkInviter(caller: string): void {
    if (this.find(caller)?.handle == null) throw refused({ gate: 'own_name', reason: 'name yourself first (person.rename)' });
    if (!this.signedIn()) throw refused({ gate: 'signin', reason: 'this main computer is not signed in at the account server' });
  }

  refreshInvite(key: string, caller: string) {
    this.checkInviter(caller);
    const invite = this.issueInvite(this.openInvite(key));
    this.changed();
    return invite;
  }

  private issueInvite(person: Person) {
    const now = this.now();
    const expires_at = new Date(now.getTime() + INVITE_DAYS * 86_400_000).toISOString();
    const ticket = person.key.toUpperCase() + Math.random().toString(36).slice(2, 8).toUpperCase();
    const link = `https://handline.dev/join/${ticket}`;
    this.unmade.delete(person.key);
    person.invited_at = now.toISOString();
    person.invited_until = expires_at;
    person.invite_link = link;
    return { accepted: true, person: person.key, link, expires_at };
  }

  /** A seed's open invite that ran out, or that no link was made for. */
  addInvite(state: 'expired' | 'failed', role: Person['role']): string {
    const added = new Date(this.now().getTime() - (state === 'expired' ? 8 * 86_400_000 : 60_000)).toISOString();
    const person = this.invitee(role, added);
    person.invited_until = state === 'expired' ? new Date(new Date(added).getTime() + INVITE_DAYS * 86_400_000).toISOString() : added;
    if (state === 'failed') this.unmade.add(person.key);
    return person.key;
  }

  private invitee(role: unknown, invited_at: string): Person {
    const person: Person = {
      key: `p${this.next++}`,
      display_name: '',
      handle: null,
      role: role === 'owner' ? 'owner' : 'member',
      removed: false,
      invited_until: null,
      invited_at,
      here: false,
      office: null,
    };
    this.people.push(person);
    return person;
  }

  /** `c` shows `office`, or none; whether the owner's office moved. The fake tracks only the owner's office. */
  shows(c: Conn, office: string | null): boolean {
    this.offices.delete(c);
    this.offices.set(c, office);
    return this.placeOwner();
  }
  /** `c` closed, and the office it told with it; whether the owner's office moved. */
  closed(c: Conn): boolean {
    return this.offices.delete(c) && this.placeOwner();
  }
  private placeOwner(): boolean {
    const owner = this.find(OWNER)!;
    const was = owner.office;
    owner.office = [...this.offices.values()].at(-1) ?? null;
    return owner.office !== was;
  }

  /** A seed's person who joined; `office`: here now, with that office open, or 'phone'. Left out, not here. */
  add(p: { display_name: string; role: Person['role']; office?: string }): string {
    const key = `p${this.next++}`;
    this.people.push({
      key,
      ...p,
      handle: handleOf(p.display_name, this.handles()),
      removed: false,
      invited_until: null,
      invited_at: null,
      here: p.office !== undefined,
      office: p.office ?? null,
    });
    this.accounts.set(key, { email: `${this.find(key)?.handle ?? key}@example.com`, provider: 'github' });
    return key;
  }

  call(method: string, p: Record<string, unknown>, caller: string): unknown {
    switch (method) {
      case 'person.invite': {
        this.checkInviter(caller);
        const failed = [...this.people].reverse().find((x) => this.unmade.has(x.key) && !x.removed);
        const now = this.now().toISOString();
        if (failed) Object.assign(failed, { role: p.role === 'owner' ? 'owner' : 'member', invited_at: now });
        return this.issueInvite(failed ?? this.invitee(p.role, now));
      }
      case 'person.new_link': {
        const who = this.find(String(p.person));
        if (!who) throw new Failure('not_found', `no such person: ${p.person}`, { what: 'person' });
        const ranOut = !!who.invited_until && !this.accounts.has(who.key) && new Date(who.invited_until) <= this.now();
        if (!ranOut && !this.unmade.has(who.key))
          throw refused({ gate: 'invite', reason: 'a new link is for an invite that ran out or got no link' });
        this.checkInviter(caller);
        return this.issueInvite(who);
      }
      case 'person.rename': {
        const name = String(p.name ?? '').trim();
        if (!name || name.length > 64 || name.includes('\n')) throw badRequest('a name is one line of 1 to 64 characters', 'name');
        const me = this.find(caller);
        if (!me) throw refused({ gate: 'person', reason: 'no such person' });
        const handles = this.handles();
        handles.delete(me.handle ?? '');
        me.display_name = name;
        me.handle = handleOf(name, handles);
        me.invited_until = null;
        me.invited_at = null;
        delete me.invite_link;
        return { accepted: true, handle: me.handle };
      }
      case 'person.set_look': {
        const me = this.find(caller);
        if (!me) throw refused({ gate: 'person', reason: 'no such person' });
        if (typeof p.look !== 'string') throw invalidParams(PERSON_LOOK_RULE, 'look');
        if (p.look === '') {
          delete me.look;
          return { accepted: true };
        }
        const look = personLookIn(p.look);
        if (!look) throw invalidParams(PERSON_LOOK_RULE, 'look');
        me.look = look;
        return { accepted: true };
      }
      case 'person.set_role': {
        const who = this.find(String(p.person));
        if (!who) throw settledGone('person', p.person);
        who.role = p.role === 'owner' ? 'owner' : 'member';
        return { accepted: true, said: 'Saved.' };
      }
      case 'person.remove':
      case 'person.leave': {
        const who = this.find(method === 'person.leave' ? caller : String(p.person));
        if (!who) throw refused({ gate: 'person', reason: 'no such person' });
        if (who.key === OWNER) throw refused({ gate: 'person', reason: 'the owner who made the team stays' });
        who.removed = true;
        who.here = false;
        who.office = null;
        this.accounts.delete(who.key);
        who.invited_until = null;
        delete who.invite_link;
        who.invited_at = null;
        return { accepted: true, said: 'Removed.' };
      }
    }
    return undefined;
  }

  private find = (key: string) => this.people.find((p) => p.key === key && !p.removed);
  private handles = () => new Set(this.people.flatMap((p) => (p.handle ? [p.handle] : [])));
}
