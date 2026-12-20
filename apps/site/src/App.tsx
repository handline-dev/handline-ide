import { Download } from '#src/Download.tsx';
import { Film } from '#src/Film.tsx';
import { Footer } from '#src/Footer.tsx';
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
      <header className="top">
        <span className="brand">Handline</span>
        <nav>
          <a href="/start">Start</a>
          <a href={sourceUrl}>Source</a>
        </nav>
      </header>
      <section className="hero">
        <h1>Build your company out of agents.</h1>
        <p className="lead">Drop in now and then and make the calls. It keeps working while you’re away, and gets better on its own.</p>
        <Download />
      </section>
      <Film />
      <List title="Does this sound familiar?" items={familiar} />
      <List title="What Handline does" items={does} />
      <Footer note="Early, and used every day to build Handline itself." />
    </main>
  );
}
