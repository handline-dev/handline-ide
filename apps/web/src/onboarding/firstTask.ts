// The first task offered on the agent step: what the repo itself suggests, and the workspace's name from its folder.

/** The workspace's name from its folder's, as workspace.create takes one: lower case, anything else a dash, from its first letter, at most 32. */
export const workspaceNameOf = (folder: string): string =>
  folder
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^[^a-z]+/, '')
    .slice(0, 32)
    .replace(/-$/, '') || 'project';
export type FactKind = 'tests' | 'issue' | 'todos' | 'uncommitted';
type Card = { kind: FactKind; title: string; note: string; task: string; more?: number };
/** What the repo itself offers to do first, one card per kind: its tests, its newest open issue (the others as a count), its TODOs, its
 *  uncommitted changes. */
export function factCards(
  f:
    | {
        test_command: string | null;
        issues: { number: number; title: string }[] | null;
        open_issues?: number | null;
        todos: number;
        uncommitted: number;
      }
    | undefined,
): Card[] {
  if (!f) return [];
  const [issue, ...others] = f.issues ?? [];
  const more = typeof f.open_issues === 'number' ? f.open_issues - 1 : others.length;
  const cards: Card[] = [];
  if (f.test_command)
    cards.push({
      kind: 'tests',
      title: 'Run the tests and fix what fails', // copy-ok: the card names the agent's task
      note: f.test_command,
      task: `Run ${f.test_command} and fix what fails.`, // copy-ok: the agent's task
    });
  if (issue)
    cards.push({
      kind: 'issue',
      title: `#${issue.number} ${issue.title}`,
      note: 'Newest open issue',
      task: `Work on issue #${issue.number}: ${issue.title}`, // copy-ok: the agent's task
      ...(more > 0 ? { more } : {}),
    });
  if (f.todos)
    cards.push({
      kind: 'todos',
      title: `Go through ${f.todos} TODOs`,
      note: 'TODO and FIXME comments',
      task: 'Go through the TODO and FIXME comments, and do the ones worth doing.', // copy-ok: the agent's task
    });
  if (f.uncommitted)
    cards.push({
      kind: 'uncommitted',
      title: `Tidy ${f.uncommitted} uncommitted changes`,
      note: 'Review and commit them',
      task: 'Review the uncommitted changes and commit them in sensible pieces.', // copy-ok: the agent's task
    });
  return cards;
}
export const LOOK_AROUND = 'Look around and propose 3 tasks worth doing next. Read only: change nothing.'; // copy-ok: the agent's task
