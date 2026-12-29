// A seeded turn of the founder's, as the daemon makes one: the question is a comment on the task, so it stays in the task once
// it is answered.
import type { Comment, Turn } from '@handline/contract';
import { FOUNDER } from '#src/founder.ts';
import type { FakeDaemon } from '#src/daemon.ts';
import type { TaskStore } from '#src/taskstore.ts';

export function asked({ task, by, ask, since }: { task: number; by: string; ask: string; since: string }): {
  comments: Comment[];
  turns: Turn[];
} {
  return {
    comments: [{ id: 1, task, author: by, at: since, text: ask }],
    turns: [{ agent: FOUNDER, ask, comment: 1, by, since, on_pass: null, evidence: null, edited: null, earlier: [] }],
  };
}

/** The two questions of the founder-turn seed, asked by `architect` and by the ui agent. */
export function seedQuestions(d: FakeDaemon, architect: string): void {
  const since = new Date().toISOString();
  for (const [id, by, title, ask] of [
    [8635, architect, 'Bell redesign: decision 2, a line for each pause', 'A, a line for each pause, or B, one line for them all?'],
    [8651, 'handline.ui', 'Chat box in bash mode: which of two looks', 'Which one: A, the whole box tinted, or B, a mark before the text?'],
  ] as const)
    d.tasks.seed({ id, from: by, to: FOUNDER, title, state: 'doing', ...asked({ task: id, by, ask, since }) });
}

/** A decision raised for the founder is a task of theirs, as the daemon makes it: its Requests row opens it, the question in it. */
export function seedDecision(tasks: TaskStore, since: string): void {
  const by = 'handline.architect'; // local-ref-ok: a fixture agent
  const title = 'Should the daemon relay through the Go front door?';
  const ask = 'Both work; relaying means one socket for every client.';
  tasks.seed({ id: 1692, from: by, to: FOUNDER, title, state: 'queued', created: since, ...asked({ task: 1692, by, ask, since }) });
}
