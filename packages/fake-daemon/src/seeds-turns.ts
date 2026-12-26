// Seeds for the founder's turn on a task: asked, answered, asked again, and a note to them.
import type { FakeDaemon } from '#src/daemon.ts';
import { FOUNDER } from '#src/founder.ts';
import { OWNER } from '#src/names.ts';
import { rest, work } from '#src/seeds-demo.ts';

type Seed = (d: FakeDaemon) => void;

const ARCH = 'handline.architect';
const ME = OWNER;
const SLEEPER = 'handline.sleeper'; // local-ref-ok: a fixture agent name

export const TURN_SEEDS: Record<string, Seed> = {
  /** The architect waits on several tasks, its own among them, with no waits_on: its chat foot names the first with its title and how many more. */
  'agent-waits-many': (d) => {
    const s = d.sessions.get(ARCH)!;
    const since = new Date(Date.now() - 12 * 60_000).toISOString();
    const tasks = [1684, 1690, 1688, 1691];
    s.fx.view = { ...s.fx.view, status: { state: 'waiting', reason: 'task', text: 'blocked by T1690', until: null, since, tasks } }; // local-ref-ok
  },

  /** The founder's turn on a task the architect holds, passed with its comment asking an A)/B) question, after a few comments. */
  'answer-turn': (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const ask =
      'Which way should the bell count a pause?\nA) One line for each pause, newest first\nB) One line for each agent, its pauses folded under it';
    const comments = [
      { id: 1, at: iso(48), author: ARCH, text: 'Started on the bell redesign. Reading how pauses are counted today.' },
      {
        id: 2,
        at: iso(31),
        author: 'handline.ui',
        text: 'The bell now shows 14 for one agent that paused 14 times. That reads as 14 problems.',
      },
      {
        id: 3,
        at: iso(12),
        author: ARCH,
        text: 'Two ways to fix it, both drawn in the attached shots. They differ only in how a repeat pause is counted.',
      },
      { id: 4, at: iso(3), author: ARCH, text: ask },
    ].map((m) => ({ ...m, task: 8809 }));
    d.tasks.seed({
      id: 8809,
      from: ME,
      to: ARCH,
      title: 'Bell redesign: how a pause is counted',
      state: 'doing',
      created: iso(55),
      body: 'The bell counts every pause as its own line. Pick how repeats are shown.',
      comments,
      turnLog: [{ at: iso(3), who: `${ARCH} → ${ME}`, text: ask, turn: 'push', comment: 4 }],
      turns: [{ agent: FOUNDER, ask, comment: 4, by: ARCH, since: iso(3), on_pass: null, evidence: null, edited: null, earlier: [] }],
      acting: FOUNDER,
    });
    d.inbox.add({ kind: 'decision', agent: ARCH, title: 'Bell redesign: how a pause is counted', body: ask, task: 8809 });
  },

  /** Three of a closed agent's tasks ask the founder, so its chat pins two asks over the box and counts the rest. */
  'agent-asks-pinned': (d) => {
    const since = new Date(Date.now() - 20 * 60_000).toISOString();
    const asks: [number, string, string][] = [
      [8811, 'Town city view: a person cannot find how to move a place', 'Move a place: A (Town · Arrange city) or B (Settings)?'],
      [8812, 'People in one cluster: who is here now', 'Several people: show them to each other, no chat. OK?'],
      [8813, 'Tab bar dimming', 'Dim the tabs of a closed pane?'],
    ];
    for (const [id, title, ask] of asks)
      d.tasks.seed({
        id,
        from: ME,
        to: SLEEPER,
        title,
        state: 'doing',
        created: since,
        turns: [{ agent: FOUNDER, ask, comment: null, by: ARCH, since, on_pass: null, evidence: null, edited: null, earlier: [] }],
        acting: FOUNDER,
      });
  },

  /** Like agent-asks-pinned, and a message to its agent starts a turn that ends a few seconds later: the pins give way to the dots and come back. */
  'agent-asks-pinned-run': (d) => {
    TURN_SEEDS['agent-asks-pinned'](d);
    d.chat.answers.set(SLEEPER, () => {
      const s = d.session(SLEEPER);
      work(d, s, { line: 'Read src/main.ts' });
      setTimeout(() => rest(d, s), 4000);
    });
  },

  /** A turn passed back and forth, each time with a comment: the architect asked, the founder answered, a note to the founder came
   * after with no turn, then it was asked again and a comment came after; and a task the architect assigned the founder with a note. */
  'turn-history': (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const first = 'Should the bell count each pause, or each agent?';
    const again = 'Which way should the bell count a pause?\nA) One line for each pause, newest first\nB) One line for each agent';
    d.tasks.seed({
      id: 8830,
      my_request: true,
      from: ME,
      to: ARCH,
      title: 'Bell: how a pause is counted',
      state: 'doing',
      created: iso(60),
      body: 'The bell counts every pause as its own line.',
      comments: [
        { id: 11, at: iso(50), author: ARCH, text: 'Reading how pauses are counted today.' },
        { id: 12, at: iso(40), author: ARCH, text: first },
        {
          id: 13,
          at: iso(30),
          author: ME,
          text: 'Each agent, but show me both first.',
          readers: [{ agent: ARCH, request: 1, state: 'read' as const, at: iso(29) }],
        },
        { id: 14, at: iso(10), author: ARCH, text: `<@${ME}> Both are drawn in the attached shots; picking one next.` },
        { id: 15, at: iso(3), author: ARCH, text: again },
        { id: 16, at: iso(1), author: 'handline.ui', text: 'B is the one the bell mock-up uses.' },
      ].map((m) => ({ ...m, task: 8830 })),
      turnLog: [
        { at: iso(40), who: `${ARCH} → ${ME}`, text: first, turn: 'push', comment: 12 },
        { at: iso(30), who: `${ME} → ${ARCH}`, text: '', turn: 'pop', comment: 13 },
        { at: iso(3), who: `${ARCH} → ${ME}`, text: again, turn: 'push', comment: 15 },
      ],
      turns: [
        { agent: FOUNDER, ask: again, comment: 15, by: ARCH, since: iso(3), on_pass: null, evidence: null, edited: null, earlier: [] },
      ],
      acting: FOUNDER,
    });
    // The same in the architect's chat, as task_comment items: its card there.
    d.chat.seed(ARCH, {
      from: ME,
      to: ARCH,
      kind: 'chat',
      tasks: [],
      body: 'Look at how the bell counts pauses.',
      at: iso(58),
      landing: 'delivered',
    });
    const lines = [
      [40, 12, 'turn', ARCH, first],
      [30, 13, 'answer', ME, 'Each agent, but show me both first.'],
      [10, 14, 'note', ARCH, `<@${ME}> Both are drawn in the attached shots; picking one next.`],
      [3, 15, 'turn', ARCH, again],
      [2, 17, 'note', ARCH, `<@${ME}> Shots for A and B are in the task.`],
    ] as const;
    for (const [min, comment, kind, who, text] of lines)
      d.chat.seedItem(ARCH, { at: iso(min), kind: 'task_comment', text, task_comment: { task: 8830, comment, kind, who, text } });
    d.tasks.seed({
      id: 8831,
      from: ARCH,
      to: ME,
      title: 'Pick the bell sound',
      state: 'doing',
      decided: { at: iso(5), ask: 'Which sound should the bell play?', asked_by: ARCH, answer: 'The soft one.' },
      created: iso(20),
      body: 'The bell needs a sound for a pause.',
      comments: [
        { id: 15, at: iso(5), author: ME, text: 'The soft one.', task: 8831 },
        // On a task the founder holds, his own comment is addressed to whom it was told, not to him.
        {
          id: 16,
          at: iso(2),
          author: ME,
          text: '<@architect> Put the pause at the bottom right.',
          task: 8831,
          readers: [{ agent: ARCH, request: 2, state: 'read' as const, at: iso(1) }],
        },
      ],
      handoffLog: [
        { at: iso(18), who: 'handline.auditor → handline.architect', text: 'The sound files are in.' },
        { at: iso(15), who: `${ARCH} → ${ME}`, text: 'Three sounds are in the attached file. Pick the one the bell plays.' },
      ],
    });
  },

  /** A recommendation the founder answered by quoting a line of it, then revised: the revision names the comment it replaces and is the
   * turn's comment now. */
  'revised-turn': (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const first = 'Ship the bell to beta now, or after the sound fix?\nI recommend now: the sound is a setting, off by default.';
    const quote = '> the sound is a setting, off by default\n\nIt should be on by default. Does that change what you recommend?';
    const revised =
      'Ship the bell to beta now, or after the sound fix?\nI recommend after the fix: with the sound on by default, it must not double-play.';
    d.tasks.seed({
      id: 8840,
      from: ME,
      to: ARCH,
      title: 'Bell: when to ship to beta',
      state: 'doing',
      created: iso(45),
      body: 'Decide when the bell goes to beta.',
      comments: [
        { id: 31, at: iso(30), author: ARCH, text: first },
        { id: 32, at: iso(20), author: ME, text: quote },
        { id: 33, at: iso(5), author: ARCH, text: revised, revises: 31 },
      ].map((m) => ({ ...m, task: 8840 })),
      turnLog: [
        { at: iso(30), who: `${ARCH} → ${ME}`, text: first, turn: 'push', comment: 31 },
        { at: iso(20), who: `${ME} → ${ARCH}`, text: '', turn: 'pop', comment: 32 },
        { at: iso(5), who: `${ARCH} → ${ME}`, text: revised, turn: 'push', comment: 33 },
      ],
      turns: [
        { agent: FOUNDER, ask: revised, comment: 33, by: ARCH, since: iso(5), on_pass: null, evidence: null, edited: null, earlier: [] },
      ],
      acting: FOUNDER,
    });
    d.inbox.add({ kind: 'decision', agent: ARCH, title: 'Bell: when to ship to beta', body: revised, task: 8840 });
  },
};
