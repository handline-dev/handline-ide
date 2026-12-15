import { Download } from '#src/Download.tsx';
import { Film } from '#src/Film.tsx';
import { sourceUrl } from '#src/release.ts';

const familiar = [
  'You cannot tell which agent is working and which has waited hours for your answer.',
  'You corrected an agent yesterday. Today another one makes the same mistake.',
  'You spend ten minutes describing a wrong button in words. Circling it would take five seconds.',
  'A one-hour job took all day, and nobody can say whether the agent worked or waited.',
];

const does = [
  'Each agent has a role and its own work. You talk to the one whose work it is.',
  'What needs you arrives as a decision: a before and after picture and one question.',
  'What you approve or send back is kept, so a correction is given once.',
];

function List({ title, items }: { title: string; items: string[] }) {
  return (
    <section className="list">
      <h2>{title}</h2>
      <ul>
        {items.map((t) => (
          <li key={t}>{t}</li>
        ))}
      </ul>
    </section>
  );
}

export function App() {
  return (
    <main>
      <header className="brand">Handline</header>
      <h1>Many agents. Only your decisions reach you.</h1>
      <p className="lead">
        A founder hires people to get time back. With AI agents it goes the other way: every agent asks you something, every result waits
        for your look, and by evening you have made dozens of small decisions and none of the large ones.
      </p>
      <p className="lead">Handline runs your agents as a company: they do the work and remember how you want it done.</p>
      <Download />
      <Film />
      <List title="Does this sound familiar?" items={familiar} />
      <List title="What Handline does" items={does} />
      <footer>
        <span>Early, and used every day to build Handline itself.</span>
        <a href={sourceUrl}>Source</a>
      </footer>
    </main>
  );
}
