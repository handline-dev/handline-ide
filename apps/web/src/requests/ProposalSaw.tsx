// A team proposal's grounds above its steps: what the lead saw of how the person works, and the team template it follows, which opens beside.
import { useRead } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { BookOpen } from 'lucide-react';
import { textOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { write } from '#src/persist/kv.ts';
import { textKey } from '#src/tools/TextTab.tsx';

const Label = ({ children }: { children: string }) => <span className="w-18 shrink-0 text-muted">{children}</span>;

export function ProposalSaw({ p }: { p: Proposal }) {
  if (!p.saw?.length && !p.follows) return null;
  return (
    <>
      {!!p.saw?.length && (
        <div className="flex gap-2 py-1">
          <Label>Saw</Label>
          <ul className="flex min-w-0 flex-1 flex-col">
            {p.saw.map((l, i) => (
              <li key={i}>{l}</li>
            ))}
          </ul>
        </div>
      )}
      {p.follows && <Follows name={p.follows.name} title={p.follows.title} />}
    </>
  );
}

/** The team template's link: a plain click opens its text beside, the app's other gestures as anywhere. */
function Follows({ name, title }: { name: string; title: string }) {
  const text = useRead('team.templates', {}).data?.teams.find((t) => t.key === name)?.text;
  const opens = textOf('case', name);
  const key = textKey(opens.slice(5));
  const keep = () => {
    if (text != null) write(key, text);
  };
  // eslint-disable-next-line no-restricted-syntax -- the opener behind useOpenable's here: a plain click opens the template beside
  const openTab = useOpenTab();
  const beside = () => openTab(opens, 'side');
  const props = useOpenable(text == null ? null : opens, { focus: keep, here: beside });
  return (
    <div className="flex min-h-7 items-center gap-2 py-1">
      <Label>Follows</Label>
      <button
        type="button"
        {...props}
        disabled={text == null}
        className="flex min-w-0 items-center gap-1 text-accent hover:underline disabled:text-muted"
      >
        <BookOpen size={14} className="shrink-0" />
        <span className="truncate">{title}</span>
      </button>
    </div>
  );
}
