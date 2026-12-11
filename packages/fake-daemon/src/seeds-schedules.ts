// Seeds for the list of schedules (Settings › Schedules, and an agent's settings): schedules that ran, one that is due, one that never
// ran, one whose cron has no sentence, and an agent whose stored value cannot be read. Each time one ran is a message from `schedule`
// in its agent's chat, so the list's jump to it has somewhere to land.
import type { FakeDaemon } from '#src/daemon.ts';
import type { FakeSchedule } from '#src/schedules.ts';

type Seed = (d: FakeDaemon) => void;

const ARCH = 'handline.architect'; // local-ref-ok
const AUD = 'handline.auditor'; // local-ref-ok
const BUILD = 'handline.term-build'; // local-ref-ok
const MIN = 60_000;

/** The nearest time after `from` (`dir` 1) or before it (-1) that is `hour`:`minute` on a day `days` takes, in this machine's zone. */
function near({
  hour,
  minute,
  days,
  dir,
  from = new Date(),
}: {
  hour: number;
  minute: number;
  days: (d: Date) => boolean;
  dir: 1 | -1;
  from?: Date;
}): Date {
  const t = new Date(from);
  t.setHours(hour, minute, 0, 0);
  while (dir * (t.getTime() - from.getTime()) <= 0 || !days(t)) t.setDate(t.getDate() + dir);
  return t;
}
const weekday = (d: Date) => d.getDay() >= 1 && d.getDay() <= 5;
const friday13 = (d: Date) => d.getDate() === 13 || d.getDay() === 5;

/** The times a schedule ran, newest first, each as a message in its agent's chat. */
function ran({
  d,
  agent,
  cron,
  message,
  times,
}: {
  d: FakeDaemon;
  agent: string;
  cron: string;
  message: string;
  times: Date[];
}): FakeSchedule['fires'] {
  return times.map((at) => {
    const request = d.chat.seed(agent, { from: 'schedule', to: agent, body: `[schedule ${cron}] ${message}`, at: at.toISOString() });
    return { at: at.toISOString(), request, ref: d.chat.find(request).ref ?? '' };
  });
}

export const SCHEDULE_SEEDS: Record<string, Seed> = {
  schedules: (d) => {
    const morning = { cron: '30 9 * * 1-5', message: 'Read the requests that are still open and say which ones wait on the founder.' };
    const audit = { cron: '0 9 13 * 5', message: "Audit the week's landed commits for missing tests." };
    const queue = { cron: '*/7 9-17 * * *', message: 'Check the build queue and restart a build that hangs.' };
    const tidy = {
      cron: '0 */2 * * *',
      message:
        'Prune the worktrees nothing uses any more. Keep one that holds uncommitted work, and say in one line which were removed. ' +
        'A worktree a task is still blocked on stays, whatever its age.',
    };
    // Odd days that are Mondays: both day fields stepped, which no short sentence says.
    const mondays = [1, 2, 3, 4, 5, 6, 7, 8].map((w) =>
      near({ hour: 9, minute: 0, days: (x) => x.getDay() === 1, dir: 1, from: new Date(Date.now() + (w - 1) * 7 * 86_400_000) }),
    );
    const odd = {
      cron: '0 9 */2 * 1',
      message: 'Read the dependency updates and say which one is safe to take.',
      at: [...new Set(mondays.filter((x) => x.getDate() % 2 === 1).map((x) => x.toISOString()))].slice(0, 3),
    };
    const last = near({ hour: 9, minute: 30, days: weekday, dir: -1 });
    const before = near({ hour: 9, minute: 30, days: weekday, dir: -1, from: last });
    const hour = new Date();
    hour.setHours(hour.getHours() + 2 - (hour.getHours() % 2), 0, 0, 0);
    d.schedules.rows = [
      {
        id: '4f1c2a9be0',
        agent: ARCH,
        ...morning,
        sentence: 'Every weekday at 09:30',
        message_more: false,
        next: near({ hour: 9, minute: 30, days: weekday, dir: 1 }).toISOString(),
        upcoming: [near({ hour: 9, minute: 30, days: weekday, dir: 1 }).toISOString()],
        due: false,
        fires: ran({
          d,
          agent: ARCH,
          cron: morning.cron,
          message: morning.message,
          times: [last, before, near({ hour: 9, minute: 30, days: weekday, dir: -1, from: before })],
        }),
      },
      {
        id: '9d3e7b1c44',
        agent: ARCH,
        ...queue,
        sentence: 'About every 7 minutes from 09:00 to 17:56',
        message_more: false,
        next: new Date(Date.now() - 3 * MIN).toISOString(),
        upcoming: [4, 11, 18].map((m) => new Date(Date.now() + m * MIN).toISOString()),
        due: true,
        fires: ran({ d, agent: ARCH, cron: queue.cron, message: queue.message, times: [new Date(Date.now() - 10 * MIN)] }),
      },
      {
        id: 'c08a61f2d7',
        agent: AUD,
        ...audit,
        sentence: 'On the 13th of every month, and also every Friday, at 09:00',
        message_more: false,
        next: near({ hour: 9, minute: 0, days: friday13, dir: 1 }).toISOString(),
        upcoming: [near({ hour: 9, minute: 0, days: friday13, dir: 1 }).toISOString()],
        due: false,
        fires: ran({
          d,
          agent: AUD,
          cron: audit.cron,
          message: audit.message,
          times: [near({ hour: 9, minute: 0, days: friday13, dir: -1 })],
        }),
      },
      {
        id: '2b77e5a013',
        agent: AUD,
        ...tidy,
        sentence: 'Every 2 hours from 00:00',
        message_more: true,
        next: hour.toISOString(),
        upcoming: [0, 2, 4].map((h) => new Date(hour.getTime() + h * 60 * MIN).toISOString()),
        due: false,
        fires: [],
      },
      {
        id: '6a0e93d5b2',
        agent: AUD,
        ...odd,
        sentence: null,
        message_more: false,
        next: odd.at[0] ?? null,
        upcoming: odd.at,
        due: false,
        fires: [],
      },
    ];
  },
  /** An agent whose stored value has a key too many: the daemon sends none of its schedules, and the list says so. */
  'schedules-unreadable': (d) => void (d.schedules.unreadable = [{ agent: BUILD, why: 'schedule 2 is {cron, message} and nothing else' }]),
};
