// Files the fake daemon's file.read serves besides its Markdown notes.

/** A code file to read (the app's code view). */
export const MAIN_TSX = `// The app's first screen: a greeting and the count of open tasks.
import { useState } from 'react';

type Props = { name: string; tasks: number };

/* Shown until the first read answers. */
const LOADING = 'Loading…';

export function Main({ name, tasks }: Props) {
  const [open, setOpen] = useState(false);
  if (tasks < 0) return <p>{LOADING}</p>;
  return (
    <main className="p-4">
      <h1>Hello, {name}</h1>
      <button type="button" onClick={() => setOpen(!open)}>
        {tasks} open tasks
      </button>
    </main>
  );
}
`;
