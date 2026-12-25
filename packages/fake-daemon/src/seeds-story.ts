// A story for the Story screen: a goal the founder worked out with the lead in its comments, and five drafts under it, each waiting
// on the one it starts after. story-review is a story whose sub-tasks were run: one finished
// and Ready for the founder, one sent back once and being worked again.
import type { FakeDaemon } from '#src/daemon.ts';
import { AFTER_JPG, BEFORE_JPG } from '#src/seedpictures.ts';
import { DEMO_MP4 } from '#src/seedvideo.ts';
import { OWNER } from '#src/names.ts';

type Seed = (d: FakeDaemon) => void;

const ARCH = 'handline.architect'; // local-ref-ok
const AUD = 'handline.auditor'; // local-ref-ok
const TERM = 'handline.term-build'; // local-ref-ok
const ME = OWNER;

/** The story's lines each draft covers; the call under the box covers none, and line 5 no draft carries yet. */
const COVERS: Record<number, number[]> = { 9401: [3], 9403: [1], 9404: [2], 9405: [4] };

type Draft = {
  id: number;
  to: string;
  title: string;
  after: number | null;
};

/** The five drafts, each after the one it starts after. */
function storyDrafts(): Draft[] {
  return [
    { id: 9401, to: TERM, title: 'Index chat messages for search', after: null },
    { id: 9402, to: AUD, title: 'chat.search on the index', after: 9401 },
    { id: 9403, to: ARCH, title: 'Search box on the chat screen', after: 9402 },
    { id: 9404, to: TERM, title: 'Highlight the matches in a message', after: 9403 },
    { id: 9405, to: AUD, title: 'Search across workspaces', after: 9402 },
  ];
}

export const STORY_SEEDS: Record<string, Seed> = {
  /** The story and its five drafts, one with a question. */
  story: (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const story = 9400;
    const chat = [
      { id: 1, at: iso(90), author: ME, text: 'I want to find an old message in a chat without scrolling.' },
      { id: 2, at: iso(86), author: ARCH, text: 'Search over every chat, or one agent at a time?' },
      { id: 3, at: iso(80), author: ME, text: 'One chat first. Across workspaces later.' },
      {
        id: 4,
        at: iso(72),
        author: ARCH,
        text: 'Five steps: index the messages, a search call, the search box, highlighted matches, then search across workspaces. They are drafts on the right; nothing has been sent.',
      },
    ].map((m) => ({ ...m, task: story }));
    const drafts = storyDrafts();
    d.tasks.seed({
      id: story,
      my_request: true,
      from: ME,
      to: ARCH,
      title: 'Story: search the chat history',
      state: 'doing',
      created: iso(95),
      body: 'Find an old message in a chat without scrolling.',
      comments: chat,
      lines: [
        { n: 1, text: 'A word typed in the search box lists the messages of this chat that hold it.' },
        { n: 2, text: 'Each match shows the word highlighted.' },
        { n: 3, text: 'A message written a minute ago is found.' },
        { n: 4, text: 'Search finds messages of the other workspaces too.' },
        { n: 5, text: 'Cmd-F puts the cursor in the search box.' },
      ],
      blockers: drafts.map((t) => ({ task: t.id, reason: '' })),
    });
    // A question on T9405, put to the founder on the task. // local-ref-ok
    const ask = 'Should a member device see the other workspaces in search, or only the one it is paired to?';
    const question = {
      comments: [{ id: 1, task: 9405, at: iso(14), author: AUD, text: ask }],
      turnLog: [{ at: iso(14), who: `${AUD} → ${ME}`, text: ask, turn: 'push' as const, comment: 1 }],
      turns: [{ agent: ME, ask, comment: 1, by: AUD, since: iso(14), on_pass: null, evidence: null, edited: null, earlier: [] }],
      acting: ME,
    };
    for (const t of drafts) {
      d.tasks.seed({
        id: t.id,
        from: ARCH,
        to: t.to,
        title: t.title,
        state: 'draft',
        parent: story,
        created: iso(70),
        body: `${t.title}. Part of T${story}.`,
        blockers: t.after ? [{ task: t.after, reason: '' }] : [],
        ...(t.id === 9405 ? question : {}),
        ...(COVERS[t.id] ? { covers: COVERS[t.id] } : {}),
      });
    }
  },

  /** story-review, where the Ready task was approved on an iPhone before this press: Approve or Send back says so as a result. */
  'story-settled': (d) => {
    STORY_SEEDS['story-review'](d);
    d.tasks.answerElsewhere(9411, { device: 'iPhone', by: 'Alex' });
  },

  /** A story with three sub-tasks run: one Ready for you with before and after pictures and a video, one working again after a Redo, one
   *  its agent took your OK for from your comment. */
  'story-review': (d) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const [story, ready, redo, taken] = [9410, 9411, 9412, 9413];
    d.tasks.seed({
      id: story,
      my_request: true,
      from: ME,
      to: ARCH,
      title: 'Story: a badge for unread chats',
      state: 'doing',
      created: iso(200),
      body: 'Show how many chats are unread.',
      blockers: [ready, redo, taken].map((task) => ({ task, reason: '' })),
    });
    const sub = ({ id, to, title, min }: { id: number; to: string; title: string; min: number }) => ({
      id,
      from: ARCH,
      to,
      title,
      parent: story,
      created: iso(min),
      body: `${title}. Part of T${story}.`,
      blockers: [],
    });
    d.tasks.seed({ ...sub({ id: ready, to: TERM, title: 'Count unread chats', min: 150 }), state: 'doing' });
    const [before, after, poster] = [
      d.uploads.add('before.jpg', BEFORE_JPG),
      d.uploads.add('after.jpg', AFTER_JPG),
      d.uploads.add('badge.jpg', AFTER_JPG),
    ];
    const video = { ...d.uploads.commentFile(d.uploads.add('badge.mp4', DEMO_MP4, 'video/mp4').id), poster: poster.id };
    const files = [before, after, poster].map((f) => d.uploads.commentFile(f.id)).concat(video);
    const result = 'Done: the count comes from chat.list. Changed from the plan: nothing. Before and after, and the badge counting up.';
    const comment = d.tasks.commentWithFiles({ task: ready, author: TERM, text: result, files });
    d.tasks.turnPush({ task: ready, comment, ask: result, agent: TERM });
    const review = {
      ready: true,
      land_by: ARCH,
      comment,
      at: iso(5),
      redo: 0,
      ok: false,
      auto: false,
      request: 'Show how many chats are unread on the sidebar.',
      fresh_eyes: 'A sidebar of chats. Each row with unread messages has a count at its right end. It matches the request.',
      summary: {
        line: 'Each chat shows how many messages are unread',
        before: 'No count on a chat',
        why: 'You see which chats need you without opening each one',
        now: 'A count at the right of each unread chat',
      },
    };
    d.tasks.seedReady(ready, review, TERM);
    // its code: a commit on the agent's branch, recorded at its finish
    const file = ({ path, added, deleted, diff }: { path: string; added: number; deleted: number; diff: string }) => ({
      path,
      repo: 'handline',
      added,
      deleted,
      binary: false,
      diff,
    });
    d.tasks.find(ready).commits = [
      {
        sha: '9411a0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7',
        repo: 'handline',
        subject: 'Unread count on each chat',
        agent: TERM,
        at: iso(40),
        branch: 'main',
        landed: false,
        files: [
          file({
            path: 'packages/app-data/src/chats.ts',
            added: 1,
            deleted: 0,
            diff: "diff --git a/packages/app-data/src/chats.ts b/packages/app-data/src/chats.ts\n--- a/packages/app-data/src/chats.ts\n+++ b/packages/app-data/src/chats.ts\n@@ -1 +1,2 @@\n export * from './list';\n+export { unread } from './unread';\n",
          }),
          file({
            path: 'packages/app-data/src/unread.ts',
            added: 1,
            deleted: 0,
            diff: 'diff --git a/packages/app-data/src/unread.ts b/packages/app-data/src/unread.ts\nnew file mode 100644\n--- /dev/null\n+++ b/packages/app-data/src/unread.ts\n@@ -0,0 +1 @@\n+export const unread = (n: number) => Math.max(0, n);\n',
          }),
        ],
      },
    ];

    d.tasks.seed({ ...sub({ id: redo, to: AUD, title: 'Draw the badge on the chat list', min: 140 }), state: 'doing' });
    const first = d.tasks.comment({ p: { task: redo, text: 'Done: a red badge on each chat row.' }, op: 'add', person: AUD, agent: true });
    d.tasks.comment({ p: { task: redo, text: 'Redo: the badge covers the agent name on the phone.' }, op: 'add', person: ME });
    d.tasks.find(redo).review = { ready: false, land_by: ARCH, comment: first, at: iso(30), redo: 1, ok: false };

    d.tasks.seed({ ...sub({ id: taken, to: TERM, title: 'Mark read on open', min: 130 }), state: 'doing' });
    const done = d.tasks.comment({ p: { task: taken, text: 'Done: opening a chat marks it read.' }, op: 'add', person: TERM, agent: true });
    const yes = d.tasks.comment({ p: { task: taken, text: 'Good, ship it.' }, op: 'add', person: ME });
    d.tasks.find(taken).review = {
      ready: false,
      land_by: ARCH,
      comment: done,
      at: iso(20),
      redo: 0,
      ok: true,
      ok_from: yes,
      summary: {
        line: 'Opening a chat marks it read.',
        before: 'A chat stayed unread until you scrolled to its end.',
        why: 'It was marked read only when its last message came into view.',
        now: 'It is read as soon as it opens.',
      },
    };
  },
};
