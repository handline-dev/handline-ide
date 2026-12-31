// What the seeds share.
import type { FakeDaemon } from '#src/daemon.ts';

/** Puts a task row in under a fixed number. */
export const task = (d: FakeDaemon, id: number, more: Parameters<FakeDaemon['tasks']['seed']>[0]) => d.tasks.seed({ ...more, id });

export const seedLoadTasks = (d: FakeDaemon, from: string, to: string) => {
  d.tasks.seed({ id: 9411, from, to, title: 'Prepare the next plan', state: 'queued' });
  d.tasks.seed({ id: 9412, from, to, title: 'Review the latest work', state: 'queued' });
};
