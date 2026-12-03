// The message box's two lists: `@` at the end of the text offers agents to name, `/` at the start of the line offers the box's commands.
// Arrows move, Enter or Tab picks, Escape closes. A `/` line is never sent as words: it runs its command, or says there is none.
import { useAgents, useDirectory, useNameOf } from '@handline/app-data';
import { AtSign, ChevronRight } from 'lucide-react';
import { useState, type KeyboardEvent, type ReactNode } from 'react';

/** A `/` command: `takes` names its argument (`/assign <name>`); run gets what follows the name. */
export type Command = { name: string; hint: string; takes?: string; icon?: ReactNode; run: (arg: string) => void };

type Entry = { key: string; label: string; hint: string; icon: ReactNode; pick: () => void };

const AT = /(?:^|\s)@(?<q>[\w.-]*)$/;
/** Whether a name starts with the typed letters, as a whole or at one of its parts (web-settings at settings). */
const starts = (word: string, q: string) =>
  word
    .toLowerCase()
    .split(/[-._]/)
    .some((part) => part.startsWith(q));
const SLASH = /^\/(?<q>\w*)$/;
const LINE = /^\/(?<name>\w+)(?:\s+(?<arg>.*))?$/;

/** `first`: agents offered before the rest, in this order (a task's parties in its comment box). */
/** `home`: the agent whose box this is; an agent of another workspace is offered with that workspace's name. */
export function useSuggest({
  draft,
  setDraft,
  commands,
  first = [],
  home,
}: {
  draft: string;
  setDraft: (v: string) => void;
  commands: Command[];
  first?: string[];
  home?: string;
}) {
  const [shut, setShut] = useState<string | null>(null); // not kept: the text Escape closed it on, closed until the text changes
  const [at, setAt] = useState(0);
  // Said for the text it was sent with; gone once the text changes.
  const [refused, setRefused] = useState<{ text: string; why: string } | null>(null);
  const agents = useAgents().data?.agents ?? [];
  const nameOf = useNameOf();
  const dir = useDirectory();
  const homeSpace = agents.find((a) => a.key === home)?.workspace;

  const mention = AT.exec(draft)?.groups?.q;
  const slash = SLASH.exec(draft)?.groups?.q;
  const q = (mention ?? slash ?? '').toLowerCase();
  const rank = (key: string) => {
    const i = first.indexOf(key);
    return i < 0 ? first.length : i;
  };
  const all: Entry[] =
    mention !== undefined
      ? agents
          .map((a) => ({ a, word: nameOf(a.key) }))
          // The parties first, then every other agent; a letter narrows both.
          .filter(({ word }) => !q || starts(word, q))
          .sort(
            (x, y) =>
              rank(x.a.key) - rank(y.a.key) || Number(!x.word.toLowerCase().startsWith(q)) - Number(!y.word.toLowerCase().startsWith(q)),
          )
          .slice(0, 8)
          .map(({ a, word }) => ({
            key: a.key,
            label: word,
            hint: homeSpace && a.workspace !== homeSpace ? (dir.workspaces.find((w) => w.key === a.workspace)?.name ?? a.workspace) : '',
            icon: <AtSign size={14} />,
            // The word is what the composer shows; the send writes it as the agent's key (app-core toRefs).
            pick: () => setDraft(draft.replace(/@[\w.-]*$/, `@${word} `)),
          }))
      : slash !== undefined
        ? commands
            .filter((c) => c.name.startsWith(q))
            .map((c) => ({
              key: c.name,
              label: `/${c.name}${c.takes ? ` <${c.takes}>` : ''}`,
              hint: c.hint,
              icon: c.icon ?? <ChevronRight size={14} />,
              // One that takes something waits for it in the box; one that does not runs now.
              pick: () => {
                if (c.takes) return setDraft(`/${c.name} `);
                setDraft('');
                c.run('');
              },
            }))
        : [];
  // Escape closes it for this text only: any change to the text (erasing included) opens it again.
  if (shut !== null && shut !== draft) setShut(null);
  const entries = shut === draft ? [] : all;
  const sel = Math.min(at, entries.length - 1);

  /** Arrows, Enter, Tab and Escape while the list is open; true when the key was the list's. */
  const onKeyDown = (e: KeyboardEvent) => {
    if (!entries.length || e.nativeEvent.isComposing) return false;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') setAt((sel + (e.key === 'ArrowDown' ? 1 : entries.length - 1)) % entries.length);
    else if (e.key === 'Enter' || e.key === 'Tab') {
      entries[sel].pick();
      setAt(0);
    } else if (e.key === 'Escape') setShut(draft);
    else return false;
    e.preventDefault();
    return true;
  };

  /** A `/` line in place of a send: runs its command and clears the box, or says there is none. True when it was one. */
  const command = (text: string) => {
    const m = LINE.exec(text.trim())?.groups;
    if (!m) return false;
    const c = commands.find((x) => x.name === m.name);
    if (!c) {
      setRefused({ text, why: `No command /${m.name}. Type / to see them.` });
      return true;
    }
    if (c.takes && !m.arg?.trim()) {
      setRefused({ text, why: `/${c.name} needs ${c.takes}.` });
      return true;
    }
    setRefused(null);
    setDraft('');
    c.run(m.arg?.trim() ?? '');
    return true;
  };

  const menu = entries.length > 0 && (
    <ul
      role="listbox"
      aria-label={mention !== undefined ? 'Agents' : 'Commands'}
      className="absolute inset-x-0 bottom-full z-10 mb-1 max-h-60 overflow-auto rounded-lg border border-border bg-bg py-1 shadow-popover"
    >
      {entries.map((e, i) => (
        <li key={e.key} role="option" aria-selected={i === sel}>
          <button
            type="button"
            onMouseDown={(ev) => ev.preventDefault()}
            onMouseEnter={() => setAt(i)}
            onClick={() => e.pick()}
            className={`flex h-8 w-full items-center gap-2 px-3 text-left text-sm ${i === sel ? 'bg-hover' : ''}`}
          >
            <span className="grid size-4 shrink-0 place-items-center text-muted">{e.icon}</span>
            <span className="shrink-0 text-fg">{e.label}</span>
            <span className="min-w-0 truncate text-muted">{e.hint}</span>
          </button>
        </li>
      ))}
    </ul>
  );

  // A `/word` no command starts with is said as it is typed, not only when sent.
  const unknown = slash && !commands.some((c) => c.name.startsWith(slash)) ? `No command /${slash}. Type / to see them.` : null;
  return { menu, onKeyDown, command, refused: unknown ?? (refused?.text === draft ? refused.why : null) };
}
