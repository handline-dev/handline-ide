import { useEffect, type ReactNode } from 'react';
import { Footer } from '#src/Footer.tsx';
import { renderLegal } from '#src/legal/render.ts';
import { AgentIcon, BookIcon, PersonIcon, ReadyIcon, StarIcon, TaskIcon } from '#src/icons.tsx';
import start from '#src/guides/start.md?raw';
import comingFrom from '#src/guides/coming-from.md?raw';
import team from '#src/guides/team.md?raw';

export type GuidePage = 'start' | 'coming-from' | 'team';

type Guide = { title: string; lead: string; text: string; before?: ReactNode; next: { label: string; href: string }; widths?: number[][] };

const STEPS = [
  { icon: <StarIcon />, name: 'Lead', like: 'your first agent' },
  { icon: <TaskIcon />, name: 'Task', like: 'like an issue' },
  { icon: <AgentIcon />, name: 'Agent', like: 'a session that remembers' },
  { icon: <ReadyIcon />, name: 'Ready', like: 'like a pull request' },
  { icon: <PersonIcon />, name: 'Approve or Send back', like: 'like Request changes' },
];

/** Lead to Approve or Send back in one row, with the loop from the end back to Agent. */
function HowItWorks() {
  return (
    <section className="loop">
      <h2>How it works</h2>
      <ol>
        {STEPS.map((s) => (
          <li key={s.name}>
            {s.icon}
            <b>{s.name}</b>
            <span>{s.like}</span>
          </li>
        ))}
      </ol>
      <p className="loop-back">
        <BookIcon />
        <b>What it learned</b>
        <span>like a CLAUDE.md line</span>
      </p>
      <p className="loop-words">Every word: Help › Words in the app</p>
    </section>
  );
}

const guides: Record<GuidePage, Guide> = {
  start: {
    title: 'Start',
    lead: 'From the download to your first decision.',
    text: start,
    next: { label: 'Coming from Claude Code or Codex', href: '/coming-from' },
  },
  'coming-from': {
    title: 'Coming from Claude Code or Codex',
    lead: 'Handline does not replace them. It runs the Claude Code and Codex you already have, as a team that keeps working when you look away.',
    text: comingFrom,
    before: <HowItWorks />,
    next: { label: 'How a team is built', href: '/team' },
  },
  team: {
    title: 'How a team is built',
    lead: 'There is no template to pick. A workspace starts with one lead, and the lead proposes the agents its work needs. Here is the team that builds Handline itself, as it runs today, and what its shape is for.',
    text: team,
    widths: [[34, 66]],
    next: { label: 'Download', href: '/' },
  },
};

export function guidePage(path: string): GuidePage | undefined {
  const name = path.replace(/\/+$/, '').slice(1);
  return Object.hasOwn(guides, name) ? (name as GuidePage) : undefined;
}

/** A guide in the legal pages' reading column, ending in the link to the next one. Its text is a Markdown file kept apart. */
export function GuideView({ page }: { page: GuidePage }) {
  const { title, lead, text, before, next, widths = [] } = guides[page];
  useEffect(() => {
    document.title = `${title} - Handline`;
  }, [title]);
  return (
    <main className="legal">
      <a className="brand" href="/">
        <span aria-hidden>←</span>
        Handline
      </a>
      <h1>{title}</h1>
      <p className="lead">{lead}</p>
      {before}
      {/* The HTML comes only from the site's own Markdown files, never from a visitor. */}
      <article dangerouslySetInnerHTML={{ __html: renderLegal(text, widths) }} />
      <a className="next" href={next.href}>
        Next: {next.label} →
      </a>
      <Footer note="Early, and used every day to build Handline itself." />
    </main>
  );
}
