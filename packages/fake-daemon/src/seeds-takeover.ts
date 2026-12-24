// An agent that took over a chat of the person's: one with a note made from it, one that only reads it.
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { sampleHandoff } from '#src/seeds-chat-samples.ts';

const ARCH = AGENTS[1].name;

export const TAKEOVER_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  takeover: (d: FakeDaemon) => {
    const iso = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    d.chat.seedItem(ARCH, {
      at: iso(20),
      kind: 'session',
      session: {
        id: 'c1',
        started: iso(20),
        handoff: sampleHandoff,
        cause: 'chat_continued',
        takeover: { chat: 'abcd1234', tool: 'claude', title: 'Fix the login redirect', note: true },
      },
    });
    d.chat.seedItem(ARCH, {
      at: iso(5),
      kind: 'session',
      session: {
        id: 'c2',
        started: iso(5),
        handoff: null,
        cause: 'chat_continued',
        takeover: { chat: 'ef567890', tool: 'codex', title: 'Plan the import', note: false },
      },
    });
  },
};
