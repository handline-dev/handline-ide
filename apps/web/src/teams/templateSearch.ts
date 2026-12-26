// The Team templates picker's search: a case-insensitive word prefix over a team's title, line, tags, job titles and agent names.
import type { Methods } from '@handline/client';

export type Templates = Methods['team.templates']['result'];
export type TeamTemplate = Templates['teams'][number];

const wordsOf = (text: string) =>
  text
    .toLowerCase()
    .split(/[^\p{L}\p{N}]+/u)
    .filter(Boolean);

/** The teams whose words start with every word typed; all of them for an empty query. */
export function matchTeams(templates: Templates, query: string): TeamTemplate[] {
  const typed = wordsOf(query);
  if (typed.length === 0) return templates.teams;
  const label = new Map(templates.tags.map((tag) => [tag.key, tag.label]));
  return templates.teams.filter((team) => {
    const words = [
      ...wordsOf(team.title),
      ...wordsOf(team.line),
      ...team.tags.flatMap((tag) => wordsOf(`${tag} ${label.get(tag) ?? ''}`)),
      ...team.agents.flatMap((agent) => [...wordsOf(agent.title), ...wordsOf(agent.name)]),
    ];
    return typed.every((word) => words.some((own) => own.startsWith(word)));
  });
}
