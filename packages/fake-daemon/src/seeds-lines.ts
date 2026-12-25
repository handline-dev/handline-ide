// A story run part way and to the end, its done lines in every state: answered by a test and by a picture, open (its sub-task done
// with nothing shown), not started, a line no sub-task covers and a sub-task covering none.
import type { LineAnswer } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { AFTER_JPG } from '#src/seedpictures.ts';
import { OWNER } from '#src/names.ts';

const ARCH = 'handline.architect'; // local-ref-ok
const AUD = 'handline.auditor'; // local-ref-ok
const TERM = 'handline.term-build'; // local-ref-ok
const UI = 'handline.ui'; // local-ref-ok
const ME = OWNER;
const TEST_FILE = 'go/internal/chat/search_test.go';

const LINES = [
  { n: 1, text: 'A word typed in the search box lists the messages of this chat that hold it.' },
  { n: 2, text: 'Each match shows the word highlighted.' },
  { n: 3, text: 'A message written a minute ago is found.' },
  { n: 4, text: 'Search finds messages of the other workspaces too.' },
  { n: 5, text: 'Cmd-F puts the cursor in the search box.' },
];

/** Each sub-task by its number after the story's. */
const SUBS = [
  { k: 1, to: TERM, title: 'Index chat messages for search', covers: [3] },
  { k: 2, to: AUD, title: 'chat.search on the index', covers: [] },
  { k: 3, to: ARCH, title: 'Search box on the chat screen', covers: [1] },
  { k: 4, to: TERM, title: 'Highlight the matches in a message', covers: [2] },
  { k: 5, to: AUD, title: 'Search across workspaces', covers: [4] },
];

function seedStory(d: FakeDaemon, { story: STORY, allDone }: { story: number; allDone: boolean }) {
  const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
  d.tasks.seed({
    id: STORY,
    my_request: true,
    from: ME,
    to: ARCH,
    title: 'Story: search the chat history',
    state: 'doing',
    created: iso(300),
    body: 'Find an old message in a chat without scrolling.',
    lines: LINES,
    blockers: [],
  });
  const picture = d.uploads.add('search-box.jpg', AFTER_JPG);
  const test = (task: number, n: number, name: string): LineAnswer => ({ n, kind: 'test', name, file: TEST_FILE, sha: 'a1b2c3d', task });
  const answers: Record<number, LineAnswer[] | undefined> = {
    1: [test(STORY + 1, 3, 'TestSearchFindsNewMessage')],
    3: [{ n: 1, kind: 'picture', name: 'search-box.jpg', attachment: picture.id, task: STORY + 3 }],
    ...(allDone ? { 5: [test(STORY + 5, 4, 'TestSearchAcrossWorkspaces')] } : {}),
  };
  for (const { k, ...s } of SUBS) {
    const done = allDone || k !== 5;
    d.tasks.seed({
      id: STORY + k,
      from: ARCH,
      to: s.to,
      title: s.title,
      state: done ? 'done' : 'doing',
      parent: STORY,
      created: iso(280),
      ...(done ? { done: iso(60) } : {}),
      body: `${s.title}. Part of T${STORY}.`,
      blockers: [],
      covers: s.covers,
      ...(answers[k] ? { answers: answers[k] } : {}),
    });
  }
  d.tasks.find(STORY + 1).commits = [
    {
      sha: 'a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0',
      repo: 'handline',
      subject: 'Index chat messages for search',
      agent: TERM,
      at: iso(70),
      branch: 'main',
      landed: true,
      files: [
        {
          path: TEST_FILE,
          repo: 'handline',
          added: 2,
          deleted: 0,
          binary: false,
          diff: `diff --git a/${TEST_FILE} b/${TEST_FILE}\n--- a/${TEST_FILE}\n+++ b/${TEST_FILE}\n@@ -1 +1,3 @@\n package chat\n+\n+func TestSearchFindsNewMessage(t *testing.T) {}\n`,
        },
      ],
    },
  ];
}

export const LINE_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** Part way: two lines shown, one open, one being worked, one no sub-task covers. */
  'story-lines': (d) => seedStory(d, { story: 9420, allDone: false }),
  /** Every sub-task done, one line still open. */
  'story-lines-done': (d) => seedStory(d, { story: 9430, allDone: true }),
  /** A reply with a picture in it, which opens in the viewer. */
  'chat-picture': (d) => {
    const shot = d.uploads.add('screen.jpg', AFTER_JPG, 'image/jpeg');
    d.chat.seed(UI, { from: UI, to: ME, body: `Here is the screen now:\n\n![screen](attachment:${shot.id})` });
  },
};
