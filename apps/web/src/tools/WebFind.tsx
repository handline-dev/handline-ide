// The Web tab's find bar (Cmd-F, Ctrl-F off the Mac): the matches in the page, stepped through with Enter and Shift-Enter.
import { ChevronDown, ChevronUp, X } from 'lucide-react';
import { useEffect, useRef, useState, type KeyboardEvent } from 'react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Input } from '#src/ui/Field.tsx';
import { webPage } from '#src/tools/webPages.tsx';

type Found = { active: number; count: number };

/** The count a find bar shows: none before a search, "No matches", or the active match of the count. */
export const foundWords = (f: Found | null) => (!f ? '' : f.count ? `${f.active} of ${f.count}` : 'No matches');

/** `asked` counts the asks for the bar: one while it is open brings the focus back to its field. */
export function WebFind({ tab, asked, onClose }: { tab: string; asked: number; onClose: () => void }) {
  const page = webPage(tab);
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => {
    field.current?.focus();
    field.current?.select();
  }, [asked]);
  const [text, setText] = useState('');
  const [found, setFound] = useState<Found | null>(null);
  useEffect(() => {
    const p = webPage(tab);
    const off = p.onFound((active, count) => setFound({ active, count }));
    return () => {
      off();
      p.stopFind(); // the highlights go with the bar
    };
  }, [tab]);
  const step = (forward: boolean) => page.find(text, { forward, fresh: false });
  const change = (t: string) => {
    setText(t);
    if (t) page.find(t, { forward: true, fresh: true });
    else {
      page.stopFind();
      setFound(null);
    }
  };
  const key = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      step(!e.shiftKey);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      onClose();
    }
  };
  return (
    <div className="flex h-9 shrink-0 items-center justify-end gap-1 border-b border-border px-2">
      {/* A wrapper sets the width: the field's own class makes it fill its row. */}
      <div className="w-64 min-w-0">
        <Input
          ref={field}
          className="h-7"
          placeholder="Find in page"
          aria-label="Find in page"
          // eslint-disable-next-line kept/use-kept -- a search box starts empty each time it opens
          value={text}
          onChange={(e) => change(e.target.value)}
          onFocus={(e) => e.target.select()}
          onKeyDown={key}
        />
      </div>
      <span className="min-w-16 px-1 text-xs text-muted tabular-nums" aria-live="polite">
        {foundWords(found)}
      </span>
      <IconButton label="Previous match (Shift-Enter)" onClick={() => step(false)} disabled={!found?.count}>
        <ChevronUp size={14} />
      </IconButton>
      <IconButton label="Next match (Enter)" onClick={() => step(true)} disabled={!found?.count}>
        <ChevronDown size={14} />
      </IconButton>
      <IconButton label="Close (Esc)" onClick={onClose}>
        <X size={14} />
      </IconButton>
    </div>
  );
}
