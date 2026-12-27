// One small company's office that plays a working day when the owner asks its lead for something (HANDLINE_FAKE_SEEDS=demo): for a
// film of the Town. Only this office is there. The lead answers the owner's message, splits the ask into three tasks for its groups, one
// of them stops to ask the owner before it charges a card, and once the owner allows it they finish and the lead says it is ready.
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { identOf, OWNER } from '#src/names.ts';
import { newSession, type Session } from '#src/session.ts';

type Step = () => void;

/** The workspace, also its lead's key; each agent's key is it, a dot and its name. */
const LEAD = 'acme';
const key = (name: string) => `${LEAD}.${name}`;
const GROUPS: [string, string[]][] = [
  ['Web', ['web', 'design']],
  ['Backend', ['api', 'payments']],
  ['QA', ['qa', 'docs']],
];
/** Those at work when the film starts, each on a task of its own: its title and its line, led by the tool. */
const AT_WORK: [string, string, string][] = [
  ['design', 'Draw the new cart icons', 'Edit Draw the new cart icons'],
  ['api', 'Speed up the order search', 'Bash Run the API tests'],
  ['docs', 'Update the shipping help page', 'Write Update the shipping help page'],
];
/** What the owner's ask turns into: who does it, its title and the line while they do it. */
const SPLIT: [string, string, string][] = [
  ['web', 'Add the Apple Pay button to checkout', 'Edit Add the Apple Pay button'],
  ['payments', 'Take Apple Pay in the payments API', 'Edit Take Apple Pay in the payments API'],
  ['qa', 'Test a real Apple Pay payment', 'Bash Run the checkout tests'],
];
const PLAN = "On it. I'll split it three ways: the button for Web, the payments API for Backend, and a real payment test for QA.";
const CHARGE = {
  command: 'stripe charges create --amount 100 --currency usd',
  reason: 'Charge a $1 test payment to check Apple Pay end to end',
};
const READY = 'Apple Pay is on staging: the button, the API and a $1 test payment all pass. Ready for your review.';
/** Ticks QA works before it stops to ask. */
const BEFORE_ASK = 4;
/** The lead opens the tasks as an agent, not as a person. */
const BY_AGENT = true;

const pause = (n: number): Step[] => Array.from({ length: n }, () => () => undefined);

/** At work on a task, its line over its head and as a step in its chat. */
export function work(d: FakeDaemon, s: Session, { line, task = null }: { line: string; task?: { id: number; title: string } | null }) {
  s.fx.view = { ...s.fx.view, doing: { text: line, at: d.iso() } };
  const [tool, ...words] = line.split(' ');
  d.chat.addItem(s.fx.name, { kind: 'tool', tool, text: words.join(' ') });
  s.fx.task = task;
  d.chat.setTurn(s.fx.name, { running: true });
  d.script.setState(s, 'running');
}
/** Done with its task, back at rest. */
export function rest(d: FakeDaemon, s: Session) {
  const { doing: _, ...view } = s.fx.view ?? {};
  s.fx.view = view;
  s.fx.task = null;
  d.chat.setTurn(s.fx.name, { running: false });
  d.script.setState(s, 'idle');
}
/** The day the owner's message starts, on the lead's queue: plan and hand out; QA's charge, once allowed, finishes it. */
function day(d: FakeDaemon) {
  const lead = d.session(LEAD);
  const qa = d.session(key('qa'));
  const made: { s: Session; id: number }[] = [];
  const handOut =
    ([name, title, line]: (typeof SPLIT)[number]): Step =>
    () => {
      const s = d.session(key(name));
      const id = d.tasks.create({ owner: s.fx.name, title }, LEAD, BY_AGENT);
      d.tasks.start(id);
      made.push({ s, id });
      work(d, s, { line, task: { id, title } });
      if (s === qa)
        qa.queue.push(...pause(BEFORE_ASK), () => d.script.openPrompt(qa, { ...CHARGE, then: () => lead.queue.push(...finish()) }));
    };
  // Allowed, each finishes in turn and the lead reports.
  const finish = (): Step[] => [
    () => work(d, lead, { line: 'Read Check the Apple Pay work' }),
    ...made.map(({ s, id }) => () => {
      d.tasks.done({ task: id, evidence: 'Done.' });
      rest(d, s);
    }),
    () => {
      // Told as a message of its own, as an agent tells the owner later: a second reply would fold into the first turn's steps.
      d.chat.say(LEAD, OWNER, READY);
      rest(d, lead);
    },
  ];
  lead.queue.push(
    () => {
      work(d, lead, { line: 'Read Look at the checkout code' });
      d.chat.setWorking(LEAD, { running: true, line: 'Reading the checkout code' });
    },
    ...pause(1),
    () => {
      d.chat.say(LEAD, OWNER, PLAN);
      rest(d, lead);
    },
    ...SPLIT.map(handOut),
  );
}

export const DEMO_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  demo: (d) => {
    d.sessions.clear();
    d.inbox.clear();
    const base = AGENTS.find((a) => a.name.endsWith('.auditor'))!;
    const at = d.iso();
    const add = (name: string, role: string) => {
      d.sessions.set(name, newSession({ ...base, name, role, state: 'idle', wall: false, task: null, view: {} }, at));
      d.structure(name);
    };
    add(LEAD, 'lead');
    for (const [, names] of GROUPS) for (const name of names) add(key(name), name);
    const ws = identOf(LEAD).workspace;
    for (const [name, agents] of GROUPS) d.groups.change({ ws, op: { op: 'make', name, agents: agents.map(key) }, by: LEAD });
    AT_WORK.forEach(([name, title, line], i) => {
      const id = 9100 + i;
      d.tasks.seed({ id, from: LEAD, to: key(name), title, state: 'doing' });
      const s = d.session(key(name));
      work(d, s, { line, task: { id, title } });
    });
    // The day plays once: a later message gets the lead's usual reply.
    d.chat.answers.set(LEAD, () => {
      d.chat.answers.delete(LEAD);
      day(d);
    });
  },
};
