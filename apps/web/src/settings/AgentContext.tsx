// An agent's settings tab, its top: who it is (its role and standing context, each edited in place under its row and in force from its next
// fresh start) and its memory notes, each removable.
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { useAgentContext, useAgentMemory, useWrite } from '@handline/app-data';
import { AnimatePresence } from 'framer-motion';
import { Brain, IdCard, Pencil, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Unfold } from '#src/ui/Grow.tsx';
import { useKept } from '@handline/app-react';
import { Block } from '#src/settings/Meter.tsx';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { RoleEditor } from '#src/settings/RoleEditor.tsx';

type Part = 'role' | 'base';
const TITLE: Record<Part, string> = { role: 'Role', base: 'Standing context' };

/** The text with its blank lines dropped, so the preview's lines carry words. */
const preview = (text: string) => text.replace(/\n\s*\n+/g, '\n').trim();

/** Its role and standing context, a row each with its first lines; Edit opens the whole text under the row. */
export function Role({ agent }: { agent: string }) {
  const context = useAgentContext(agent).data;
  const set = useWrite('agent.context.set', agent);
  const [open, setOpen] = useKept<Part | undefined>(`context-open:${agent}`, undefined);
  const keep = useKeepPlace(open);
  if (!context) return null;
  const save = (part: Part, text: string, saved: () => void) => {
    if (text.trim() === (context[part]?.text ?? '').trim()) {
      saved();
      return setOpen(undefined);
    }
    set.mutate(
      { agent, [part]: text },
      {
        onSuccess: () => {
          saved();
          setOpen((o) => (o === part ? undefined : o));
        },
      },
    );
  };
  return (
    <Block icon={<IdCard size={16} />} title="Who it is" note="From its next start">
      <ul className="flex flex-col">
        {(['role', 'base'] as const).map((part) => (
          <li key={part} className="border-t border-border first:border-t-0">
            <div className="flex items-start gap-3 px-4 py-2.5">
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="text-sm text-fg">{TITLE[part]}</span>
                {open !== part && (
                  <span className="line-clamp-4 text-xs whitespace-pre-line text-muted">
                    {preview(context[part]?.text ?? '') || 'None'}
                  </span>
                )}
              </span>
              <Button
                variant="ghost"
                size="sm"
                icon={<Pencil />}
                {...keep}
                aria-expanded={open === part}
                className={open === part ? 'invisible' : ''}
                onClick={() => setOpen(part)}
              >
                Edit
              </Button>
            </div>
            <AnimatePresence initial={false}>
              {open === part && (
                <RoleEditor
                  name={`context-draft:${agent}:${part}`}
                  initial={context[part]?.text ?? ''}
                  busy={set.isPending}
                  save={(text, saved) => save(part, text, saved)}
                  close={() => setOpen(undefined)}
                />
              )}
            </AnimatePresence>
          </li>
        ))}
      </ul>
    </Block>
  );
}

/** Its memory notes, one row each: the note's name and what it is about, removable. */
export function Memory({ agent }: { agent: string }) {
  const notes = useAgentMemory(agent).data?.notes;
  const remove = useWrite('agent.memory.remove', agent);
  const [shown, setShown] = useState<string>();
  const keep = useKeepPlace(shown);
  if (!notes) return null;
  return (
    <Block icon={<Brain size={16} />} title={`Memory · ${notes.length}`}>
      {!notes.length && <p className="px-4 py-2.5 text-sm text-muted">None yet</p>}
      {!!notes.length && (
        <ul className="flex flex-col">
          {notes.map((n) => {
            const removeFile = () => remove.mutate({ agent, name: n.file });
            return (
              <li key={n.file} className="group border-t border-border first:border-t-0">
                <div className="flex items-center gap-1 px-4 py-2.5 hover:bg-hover/30">
                  <span className="mr-2 flex min-w-0 flex-1 flex-col">
                    <span className="text-sm text-fg">{n.name}</span>
                    <span className="line-clamp-2 text-xs text-muted">{n.description || n.body}</span>
                  </span>
                  <Button
                    size="sm"
                    variant="ghost"
                    {...keep}
                    aria-expanded={shown === n.file}
                    className={shown === n.file ? '' : 'opacity-0 group-hover:opacity-100 focus-visible:opacity-100'}
                    onClick={() => setShown(shown === n.file ? undefined : n.file)}
                  >
                    {shown === n.file ? 'Hide' : 'Show'}
                  </Button>
                  <IconButton
                    label="Remove this note"
                    className="opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
                    onClick={removeFile}
                  >
                    <Trash2 size={14} />
                  </IconButton>
                </div>
                <Unfold open={shown === n.file}>
                  <p className="px-4 pb-3 text-sm whitespace-pre-wrap text-fg">{n.body}</p>
                </Unfold>
              </li>
            );
          })}
        </ul>
      )}
    </Block>
  );
}
