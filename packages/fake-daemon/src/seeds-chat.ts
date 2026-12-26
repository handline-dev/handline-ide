// Seeds for the chat screen.
import { AFTER_JPG, BEFORE_JPG } from '#src/seedpictures.ts';
import type { TaskDetail, TranscriptItem } from '@handline/client';
import type { FakeDaemon } from '#src/daemon.ts';
import { FOUNDER } from '#src/founder.ts';
import { task } from '#src/seedkit.ts';
import { newSession } from '#src/session.ts';
import { STEP_SEEDS } from '#src/seeds-steps.ts';
import { SEAT_SEEDS } from '#src/seeds-seats.ts';
import { answeredCaptures } from '#src/seeds-captures.ts';
import { CARD_SEEDS } from '#src/seeds-chat-cards.ts';
import { MACOS_SEEDS } from '#src/seeds-macos.ts';
import { TAKEOVER_SEEDS } from '#src/seeds-takeover.ts';
import { OWNER } from '#src/names.ts';
import { sampleHandoff, solidPng } from '#src/seeds-chat-samples.ts';
export { SEAT_BY_NAME } from '#src/seeds-seats.ts';

type Seed = (d: FakeDaemon) => void;

const ARCH = 'handline.architect';
const ME = OWNER;

/** A line at each start and end in its chat; the seat's record reads as chat.transcript with agent a7 and the task. */
function alongside(d: FakeDaemon, { waiting }: { waiting: boolean }): void {
  const ago = (m: number) => new Date(Date.now() - m * 60_000).toISOString();
  for (const [seat, id, title] of [
    ['a7', 9460, 'Tab bar dimming'],
    ['a8', 9458, 'Spinner sizes'],
    ['a9', 9457, 'Toast spacing'],
  ] as const) {
    // A task that went to a seat is the seat's, as the daemon gives it.
    const waits = waiting && id === 9457;
    task(d, id, {
      id,
      from: ME,
      to: seat,
      title,
      state: id === 9460 ? 'doing' : waits ? 'queued' : 'done',
      ...(waits && {
        waiting: { on: 'founder' },
        turns: [{ agent: FOUNDER, ask: 'Look', by: 'a9', since: ago(5), on_pass: null, evidence: null, edited: null, history: [] }],
        acting: FOUNDER,
      }),
    } as never);
    // A seat whose task is over stays, with none.
    const held = id === 9460 || waits ? { id, title } : null;
    const hired = newSession({ ...d.sessions.get(ARCH)!.fx, name: seat, task: held, view: { hired_from: ARCH } }, ago(10));
    d.sessions.set(seat, hired);
  }
  d.chat.seedItem(ARCH, { kind: 'reply', text: 'Checking each settings page in dark…', at: ago(9) });
  // Each side task starts, and two of them are handed off: as the daemon writes it, a line at each start and each end.
  const line = ({ task_id, seat, at, ended }: { task_id: number; seat: string; at: number; ended?: 'handed_off' }) =>
    d.chat.seedItem(ARCH, {
      kind: 'concurrent_work',
      concurrent_work: { task_id, seat, phase: ended ? 'ended' : 'started', ...(ended ? { ended } : {}) },
      at: ago(at),
    });
  line({ task_id: 9458, seat: 'a8', at: 8 });
  line({ task_id: 9457, seat: 'a9', at: 7 });
  line({ task_id: 9460, seat: 'a7', at: 3 });
  line({ task_id: 9458, seat: 'a8', at: 2, ended: 'handed_off' });
  if (!waiting) line({ task_id: 9457, seat: 'a9', at: 1, ended: 'handed_off' });
  d.chat.seedItem('a7', { kind: 'tool', tool: 'Read', text: 'src/Workspace.tsx', at: ago(3) });
  d.chat.seedItem('a7', { kind: 'reply', text: 'The dimmed tab bar uses opacity; switching it to the unfocused colours.', at: ago(2) });
  d.chat.seedItem('a7', { kind: 'tool', tool: 'Edit', text: 'src/styles.css', at: ago(2) });
  d.chat.seedItem('a7', {
    kind: 'tool',
    tool: 'Bash',
    text: 'pnpm --dir apps/web exec tsc --noEmit -p . 2>&1 | tail -3; pnpm --dir apps/web exec eslint src/Workspace.tsx src/styles.css 2>&1 | tail -3',
    description: 'Typecheck and lint the web app',
    at: ago(1),
  });
}

export const CHAT_SEEDS: Record<string, Seed> = {
  ...STEP_SEEDS,
  ...SEAT_SEEDS,
  ...MACOS_SEEDS,
  ...CARD_SEEDS,
  ...TAKEOVER_SEEDS,
  /** handline.architect works with two tasks beside its own, done by its seats a7 (T9460, running) and a8 (T9458, done). */
  alongside: (d) => alongside(d, { waiting: false }),
  /** The same, with T9457 still beside it and waiting on the founder: its row shows the hand, not a turning mark. */
  'alongside-waiting': (d) => alongside(d, { waiting: true }),
  /** An agent's plan of this turn as one plan item: two steps done, the third in progress for four minutes, two to go. */
  plan: (d) => {
    const ago = (m: number) => new Date(Date.now() - m * 60_000).toISOString();
    d.chat.seedItem(ARCH, {
      kind: 'plan',
      at: ago(12),
      started_at: ago(4),
      steps: [
        { text: 'Read the chat code', status: 'completed' },
        { text: 'Add the plan item', status: 'completed' },
        { text: 'Write the contract tests', status: 'in_progress' },
        { text: 'Run the checks', status: 'pending' },
        { text: 'Hand it to the lander', status: 'pending' },
      ],
    });
  },
  /** Two restarts back to back for changed team rules, as the daemon words them: the chat shows one line. */
  restarts: (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const changed = 'team rules changed (shared/team/handline.md)';
    for (const [n, min] of [
      [1, 4],
      [2, 3],
    ] as const)
      d.chat.seedItem(ARCH, {
        at: iso(min),
        kind: 'session',
        session: { id: `r${n}`, started: iso(min), handoff: null, handoff_note: null, resumed: true, cause: 'settings_applied', changed },
      });
  },
  /** A restart for team instructions and rules under way after one that is done, in the daemon's words (T9059): the done one is one short
   * line, the live one sits in the turn's row at the chat's foot. */
  restarting: (d) => {
    const at = new Date(Date.now() - 3 * 60_000).toISOString();
    const team = 'team instructions changed (team.yaml, the agent list or a Handline update)';
    d.chat.seedItem(ARCH, {
      at,
      kind: 'session',
      session: {
        id: 'r1',
        started: at,
        handoff: null,
        handoff_note: sampleHandoff,
        resumed: true,
        cause: 'restart',
        changed: `${team}, team rules changed, ${team}, team rules changed (w1)`,
        changed_lines: [
          {
            part: 'team rules',
            added: ['- 대표님께 화면을 보일 때는 첨부 이미지로 보낸다.'],
            removed: ['- 대표님께 화면을 보일 때는 아티팩트 링크로 보낸다.'],
            text: '# Rules for team handline\n\n- Keep messages short.\n- 대표님께 화면을 보일 때는 첨부 이미지로 보낸다.\n- PR 없이 main에 직접 올린다.\n',
          },
          {
            part: 'team instructions',
            added: Array.from({ length: 12 }, (_, i) => `ui rule ${i + 1}: keep messages short`),
            removed: ['ui: handline.ui'],
          },
        ],
      },
    });
    const s = d.sessions.get(ARCH)!;
    s.fx.view = {
      ...s.fx.view,
      handoff: {
        cause: 'settings_applied',
        phase: 'waiting',
        since: new Date().toISOString(),
        settings: ['team instructions', 'team rules'],
      },
    };
  },
  /** A restart with no change named: the dialog shows only the handoff note the agent wrote (T9227). */
  'restart-handoff': (d) => {
    const at = new Date(Date.now() - 60_000).toISOString();
    d.chat.seedItem(ARCH, {
      at,
      kind: 'session',
      session: { id: 'rh', started: at, handoff: null, handoff_note: sampleHandoff, resumed: true, cause: 'restart' },
    });
  },
  /** A person's move kept for the end of the turn, after one that landed without a note and one that could not run (T8905). */
  'move-scheduled': (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    d.chat.seedItem(ARCH, {
      at: iso(30),
      kind: 'account_moved',
      account_moved: {
        from: 'alpha',
        to: 'beta',
        cause: 'manual',
        note_written: false,
        resumed: true,
        reason: 'You moved it.',
      },
    });
    d.chat.seedItem(ARCH, { at: iso(10), kind: 'move_failed', move_failed: { to: 'gamma', reason: 'gamma is at its usage limit' } });
    const s = d.sessions.get(ARCH)!;
    s.fx.view = { ...s.fx.view, pending_move: { to: 'alpha', since: iso(1), phase: 'scheduled' } };
  },
  /** ! lines (T8684). */
  bash: (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const line = (min: number, body: string, item: Partial<TranscriptItem>) => {
      const request = d.chat.seed(ARCH, { from: ME, to: ARCH, body: `!${body}`, at: iso(min), landing: 'delivered' });
      d.chat.seedItem(ARCH, { at: iso(min), kind: 'bash', command: body, request, ...item });
    };
    line(9, 'git log --oneline -3', {
      done: true,
      stdout: 'd3d1fa0 Requests\ncd13127 Removes step 49\ne49eecd Hard rule',
      dropped_lines: 12,
    });
    line(8, 'ls /no/such/path', { done: true, stderr: 'ls: /no/such/path: No such file or directory' });
    line(7, 'true', { done: true });
    d.chat.seed(ARCH, {
      from: ME,
      to: ARCH,
      body: '!npm test',
      at: iso(6),
      landing: 'delivered',
      receipt: { state: 'unknown', uuid: 'seed-bash-lost' },
    });
    d.chat.seedItem(ARCH, { at: iso(5), kind: 'bash', command: 'pwd', done: true, stdout: '/Users/user/work' });
    line(1, 'sleep 600', { done: false });
  },

  /** The founder's message made into a task: its delivery carries the same words and draws as the task card only. */
  'founder-task': (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const words = 'Make Back and Forward work inside Town too.';
    d.tasks.seed({ id: 1730, from: ME, to: ARCH, title: 'Town: Back and Forward work inside Town', state: 'doing' });
    d.chat.seed(ARCH, { from: ME, to: ARCH, body: words, at: iso(6), landing: 'delivered' });
    d.chat.seed(ARCH, {
      from: ME,
      to: ARCH,
      kind: 'task',
      tasks: [{ id: 1730, title: 'Town: Back and Forward work inside Town' }],
      body: words,
      at: iso(5),
      landing: 'delivered',
    });
    d.chat.seed(ARCH, { from: ARCH, to: ME, body: 'Made it T1730; on it now.', at: iso(4), landing: 'delivered' }); // local-ref-ok: a fake agent's words
  },

  /** A task the agent opened for another, and its say to the founder about it (task.new say): one line of that task's card. */
  'task-say': (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const title = 'Requests: mark the rows with something new';
    d.tasks.seed({ id: 1720, from: ARCH, to: 'handline.ui', title, state: 'doing' });
    d.chat.seed(ARCH, { from: ME, to: ARCH, body: 'Mark the new rows in Requests.', at: iso(8), landing: 'delivered' });
    const tasks = [{ id: 1720, title }];
    d.chat.seed(ARCH, {
      from: ARCH,
      to: 'handline.ui',
      kind: 'task',
      tasks,
      body: `T1720 opened for ui: ${title}`,
      at: iso(6),
      landing: 'delivered',
    });
    d.chat.seed(ARCH, {
      from: ARCH,
      to: ME,
      kind: 'say',
      tasks,
      body: 'ui marks them blue, as the sidebar dot does.',
      at: iso(6),
      landing: 'delivered',
    });
  },

  /** Chat messages with one-tap actions: OK / No on an open task the founder owns. */
  'chat-actions': (d) => {
    const at = Date.now();
    const iso = (min: number) => new Date(at + min * 60_000).toISOString();
    task(d, 6902, {
      id: 6902,
      from: ARCH,
      to: ME,
      title: 'Open task the founder owns',
      body: 'The plan has three steps: the chat first, then the task page, then Usage.\n\nSay if the order should change.',
      state: 'doing',
      priority: 2,
      time_box: '1h',
      clock: { length_s: 3600, default: false, start: iso(-18), end: iso(42), overdue_since: null, told: 0, left_s: 2520 },
      segments: [
        { kind: 'queued', on: null, text: 'queued', task: null, from: iso(-20), to: iso(-18), seconds: 120 },
        { kind: 'working', on: null, text: '', task: null, from: iso(-18), to: iso(0), seconds: 1080 },
      ],
      // What its calls cost, by two agents on two models, for the line under the clock.
      spend: {
        usd: 3.42,
        minutes: 17,
        by_agent: { [ARCH]: 2.61, 'handline.auditor': 0.81 }, // local-ref-ok
        by_model: { 'claude-opus-4-5': 3.1, 'claude-haiku-4-5': 0.32 },
        unpriced_tokens: { input: 0, output: 0, cache_read: 0, cache_write: 0 },
      },
      comments: [
        { id: 9501, task: 6902, author: ARCH, at: iso(-12), text: 'The plan is ready to read.' },
        { id: 9502, task: 6902, author: ME, at: iso(-9), text: 'Reading it now.' },
        // A step only the founder can do, which the agent does not wait on.
        {
          id: 9503,
          task: 6902,
          author: ARCH,
          at: iso(-6),
          text: 'When you can: log in to the App Store on the Mac mini, so it can install Xcode.',
          later: ME,
          later_open: true,
        },
        // A sign-in only the founder can do, on the agent's own page.
        {
          id: 9504,
          task: 6902,
          author: ARCH,
          at: iso(-3),
          text: 'Please sign in to the store console on my page.',
          page: { agent: ARCH, source: 'browser' },
        },
      ],
    });
    // Calls on a provider with no known list price: its tokens by kind beside the priced dollars, or alone.
    const unknown = { input: 900_000, output: 300_000, cache_read: 0, cache_write: 0 };
    const costed = (id: number, title: string, spend: NonNullable<TaskDetail['spend']>) =>
      task(d, id, { id, from: ME, to: ARCH, title, state: 'doing', priority: 2, spend, comments: [] });
    costed(6903, 'Calls at a known and an unknown price', {
      usd: 3.4,
      minutes: 17,
      by_agent: { [ARCH]: 3.4 },
      by_model: { 'claude-opus-4-5': 3.4 },
      unpriced_tokens: unknown,
    });
    costed(6904, 'Calls at an unknown price only', { usd: 0, minutes: 17, by_agent: {}, by_model: {}, unpriced_tokens: unknown });
    d.chat.seed(ARCH, {
      from: ARCH,
      to: ME,
      body: 'T6902 is yours. Is it fine to go ahead?', // local-ref-ok
      tasks: [{ id: 6902, title: 'Open task the founder owns' }],
      actions: [
        { key: 'ok', label: 'OK', verb: 'task.done', task: 6902, params: { task: 6902 } },
        { key: 'no', label: 'No', verb: 'task.handoff', task: 6902, params: { task: 6902, to: ARCH }, needs: 'note' },
      ],
    });
  },

  /** The architect is working; one message of the founder is taken as a task, one still waits to be sent, and an answered request sits in the chat. */
  /** The founder's message with a marked picture's lines and its marks block: the bubble shows the lines only. */
  'chat-marks': (d) => {
    const text = 'Why does the Ultra reset not lift the line?';
    const block = JSON.stringify([{ n: 1, shape: 'box', x: 1976, y: 218, w: 49, h: 501, text }]);
    d.chat.seed(ARCH, {
      from: ME,
      to: ARCH,
      body: `1. ${text}\n\`\`\`marks\n${block}\n\`\`\``,
      at: new Date(Date.now() - 120_000).toISOString(),
      landing: 'delivered',
    });
  },
  'chat-live': (d) => {
    const at = Date.now();
    const iso = (min: number) => new Date(at + min * 60_000).toISOString();
    d.chat.seed(ARCH, { from: ME, to: ARCH, body: 'Please fix the login screen.', at: iso(-30), request_task: 7140 });
    d.chat.seedItem(ARCH, {
      at: iso(-20),
      kind: 'prompt',
      open: false,
      prompt: {
        id: 'live1',
        agent: ARCH,
        kind: 'permission',
        tool: 'Bash',
        command: 'go vet ./...',
        lines: [],
        options: [],
        since: iso(-20),
      },
      answer: { label: 'Withdrawn', by: '', at: iso(-20) },
    });
    answeredCaptures(d, { agent: ARCH, at: iso(-19) });
    d.chat.seed(ARCH, {
      from: ME,
      to: ARCH,
      body: 'And run the tests after.',
      at: iso(-1),
      landing: 'queued',
      landed_at: null,
      delivered_at: null,
    });
    d.chat.setTurn(ARCH, { running: true });
  },

  /** A long chat with the architect: 120 messages (four pages), every seventh with a picture, for paging up through history. */
  'chat-long': (d) => {
    const png = solidPng(240, 160);
    for (let n = 1; n <= 120; n++) {
      const mine = n % 2 === 0;
      const shot = n % 7 === 0 ? d.uploads.add(`shot-${n}.png`, png) : null;
      d.chat.seed(ARCH, {
        from: mine ? ME : ARCH,
        to: mine ? ARCH : ME,
        body: `Message ${n}. ${'A line of the talk. '.repeat(1 + (n % 5))}`,
        ...(shot ? { attachments: [{ id: shot.id, name: shot.name, mime: 'image/png', bytes: png.length }] } : {}),
      });
    }
  },
  /** A reply with a Markdown file attached, which opens in a tab of its own (T9241). */
  'doc-attachment': (d) => {
    const md = Buffer.from(
      "# Memory scope\n\nWhere each kept line goes:\n\n- **repo**: into that repo's AGENTS.md\n- **agent**: stays, as its lessons\n- **task**: deleted once done\n\n| Kind | Count |\n| --- | --- |\n| repo | 76 |\n| agent | 50 |\n",
    );
    const doc = d.uploads.add('memory-scope.md', md, 'text/markdown');
    d.chat.seed(ARCH, {
      from: ARCH,
      to: ME,
      body: 'The classification is attached.',
      attachments: [{ id: doc.id, name: doc.name, mime: 'text/markdown', bytes: md.length }],
    });
  },
  /** The person dropped a folder of screenshots and a note into a chat: it opens as its files. */
  'folder-attachment': (d) => {
    const shots = [1, 2, 3, 4, 5, 6, 7].map((i) => ({
      path: `Screenshot ${i}.jpg`,
      data: i % 2 ? BEFORE_JPG : AFTER_JPG,
      mime: 'image/jpeg',
    }));
    const folder = d.uploads.addFolder('screenshot', [
      ...shots,
      { path: 'notes.md', data: Buffer.from('# Notes\n'), mime: 'text/markdown' },
    ]);
    d.chat.seed(ARCH, { from: ME, to: ARCH, body: 'These are the screens.', attachments: [folder] });
  },
  /** Command fences to run in the terminal (T8770): a reply with one never run and one that failed, and the person's own console lines. */
  commands: (d) => {
    const at = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    d.chat.seed(ARCH, {
      from: ME,
      to: ARCH,
      body: 'This is what I ran:\n```console\n$ gh auth status\nYou are not logged in\n```',
      at: at(6),
      landing: 'delivered',
    });
    const id = d.chat.seedItem(ARCH, {
      at: at(5),
      kind: 'reply',
      text: 'Log in needs your password, so run it yourself:\n```bash\ngh auth login --web\n```\nThen check the push again:\n```sh\ngit push origin t8770\n```',
    });
    const item = d.chat.agentReply(ARCH, id)!;
    d.chat.changeItem(ARCH, item, {
      runs: [{ block: `r${id}:1`, terminal: '%91', started_at: at(4), state: 'failed', exit: 128, seconds: 2 }],
    });
  },
};
