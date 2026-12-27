// The fake daemon's schedules: schedules.list over the rows a seed or a test puts in. Read-only, as the daemon's is: a schedule comes
// to exist by a proposal, which the fake does not apply.
import type { Methods } from '@handline/contract';
import { Failure } from '#src/errors.ts';
import type { Session } from '#src/session.ts';

type Reply = Methods['schedules.list']['result'];
export type FakeSchedule = Reply['schedules'][number];
const NEXT_DAYS = 3;
const MS_DAY = 86_400_000;

/** The machine's zone as the daemon gives it: its short name and its minutes east of UTC now. */
function zoneOf(now: Date): Reply['zone'] {
  const name = new Intl.DateTimeFormat('en-US', { timeZoneName: 'short' }).formatToParts(now).find((p) => p.type === 'timeZoneName');
  return { name: name?.value ?? 'UTC', offset_min: -now.getTimezoneOffset() };
}

export class FakeSchedules {
  /** Every agent's schedules, in the order the list gives them. */
  rows: FakeSchedule[] = [];
  /** The agents whose stored value cannot be read. */
  unreadable: Reply['unreadable'] = [];
  private host: { now: () => Date; sessions: ReadonlyMap<string, Session>; changeLater: (update: () => void) => void };

  constructor(host: { now: () => Date; sessions: ReadonlyMap<string, Session>; changeLater: (update: () => void) => void }) {
    this.host = host;
  }

  owns = (method: string): boolean => method === 'schedules.list' || method === 'schedule.adopt';

  call(method: string, p: Record<string, unknown>): Reply | { agent: string; suggestion: string } {
    return method === 'schedule.adopt' ? this.adopt(p) : this.list(p);
  }

  /** Turns on one suggestion of the agent's template: it is on in the agent's view, and a row with the next three days at 09:00
   *  (the fake does not read the cron) is in the list. Adopting one that is on again leaves it as it is. */
  private adopt(p: Record<string, unknown>): { agent: string; suggestion: string } {
    const agent = String(p.agent);
    const session = this.host.sessions.get(agent);
    if (!session) throw new Failure('not_found', `no such agent: ${agent}`, { what: 'agent', name: agent });
    const template = session.fx.view?.template;
    const suggestion = template?.suggestions.find((x) => x.id === p.suggestion);
    if (!template || !suggestion)
      throw new Failure('not_found', `no such suggestion: ${String(p.suggestion)}`, { what: 'suggestion', name: p.suggestion });
    if (suggestion.on) return { agent, suggestion: suggestion.id };
    const day = (n: number) => {
      const t = new Date(this.host.now().getTime() + n * MS_DAY);
      t.setHours(9, 0, 0, 0);
      return t.toISOString();
    };
    const upcoming = Array.from({ length: NEXT_DAYS }, (_, i) => day(i + 1));
    this.host.changeLater(() => {
      session.fx.view = {
        ...session.fx.view,
        template: { ...template, suggestions: template.suggestions.map((x) => (x.id === suggestion.id ? { ...x, on: true } : x)) },
      };
      this.rows.push({
        id: suggestion.id,
        agent,
        cron: suggestion.cron,
        message: suggestion.message,
        message_more: false,
        sentence: suggestion.sentence,
        next: upcoming[0],
        upcoming,
        due: false,
        fires: [],
      });
    });
    return { agent, suggestion: suggestion.id };
  }

  private list(p: Record<string, unknown>): Reply {
    const zone = zoneOf(this.host.now());
    if (p.agent === undefined) return { schedules: this.rows, unreadable: this.unreadable, zone };
    const agent = p.agent;
    if (typeof agent !== 'string' || !this.host.sessions.has(agent))
      throw new Failure('not_found', `no such agent: ${String(agent)}`, { what: 'agent', name: agent });
    return {
      schedules: this.rows.filter((r) => r.agent === agent),
      unreadable: this.unreadable.filter((u) => u.agent === agent),
      zone,
    };
  }
}
