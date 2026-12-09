// The first task offered on the agent step: what the repo itself suggests, and the workspace's name from its folder.

/** The workspace's name from its folder's, as workspace.create takes one: lower case, anything else a dash, from its first letter, at most 32. */
export const workspaceNameOf = (folder: string): string =>
  folder
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^[^a-z]+/, '')
    .slice(0, 32)
    .replace(/-$/, '') || 'project';
type Card = { title: string; note: string; task: string };
/** What the repo itself offers to do first: its tests, its newest open issues, its TODOs, its uncommitted changes. */
export function factCards(
  f: { test_command: string | null; issues: { number: number; title: string }[] | null; todos: number; uncommitted: number } | undefined,
): Card[] {
  if (!f) return [];
  return [
    ...(f.test_command
      ? [{ title: 'Run the tests and fix what fails', note: 'Its own tests', task: `Run ${f.test_command} and fix what fails.` }] // copy-ok: the agent's task
      : []),
    ...(f.issues ?? []).map((i) => ({
      title: `#${i.number} ${i.title}`,
      note: 'Open issue',
      task: `Work on issue #${i.number}: ${i.title}`, // copy-ok: the agent's task
    })),
    ...(f.todos
      ? [
          {
            title: `Go through ${f.todos} TODOs`,
            note: 'TODO and FIXME comments',
            task: 'Go through the TODO and FIXME comments, and do the ones worth doing.', // copy-ok: the agent's task
          },
        ]
      : []),
    ...(f.uncommitted
      ? [
          {
            title: `Tidy ${f.uncommitted} uncommitted changes`,
            note: 'Review and commit them',
            task: 'Review the uncommitted changes and commit them in sensible pieces.', // copy-ok: the agent's task
          },
        ]
      : []),
  ];
}
export const LOOK_AROUND = 'Look around and propose 3 tasks worth doing next. Read only: change nothing.'; // copy-ok: the agent's task
