import { Check } from 'lucide-react';
// One "Who it is" part edited in place: the box opens under its row, Save or Cancel closes it.
import { motion } from 'framer-motion';
import { useKept } from '@handline/app-react';
import { type SubmitEvent, type KeyboardEvent } from 'react';
import { spring } from '#src/motion.ts';
import { Button } from '#src/ui/Button.tsx';

const BOX =
  'h-72 w-full resize-y rounded-md border border-border bg-bg px-2 py-1.5 font-mono text-sm text-fg outline-none focus:border-accent';

export function RoleEditor({
  name,
  initial,
  busy,
  save,
  close,
}: {
  /** What its draft is kept under until it is saved or cancelled. */
  name: string;
  initial: string;
  busy: boolean;
  /** Saves `text`, calling `saved` once it is kept. */
  save: (text: string, saved: () => void) => void;
  close: () => void;
}) {
  const [value, setValue, drop] = useKept(name, initial);
  const cancel = () => {
    drop();
    close();
  };
  const same = value === initial;
  const saveChanged = () => {
    if (!busy && !same) save(value, drop);
  };
  const saveRole = (ev: SubmitEvent<HTMLFormElement>) => {
    ev.preventDefault();
    saveChanged();
  };
  const saveOrCloseOnKey = (ev: KeyboardEvent<HTMLTextAreaElement>) => {
    const send = ev.key === 'Enter' && (ev.metaKey || ev.ctrlKey);
    if (ev.key !== 'Escape' && !send) return;
    ev.preventDefault();
    if (ev.key === 'Escape') cancel();
    else saveChanged();
  };
  return (
    <motion.div
      initial={{ height: 0, opacity: 0 }}
      animate={{ height: 'auto', opacity: 1 }}
      exit={{ height: 0, opacity: 0 }}
      transition={spring}
      className="overflow-hidden"
    >
      <form className="flex flex-col gap-2 px-4 pt-1 pb-3" onSubmit={saveRole}>
        <textarea autoFocus value={value} onChange={(ev) => setValue(ev.target.value)} onKeyDown={saveOrCloseOnKey} className={BOX} />
        <div className="flex justify-end gap-2">
          <Button onClick={cancel}>Cancel</Button>
          <Button type="submit" variant="primary" icon={<Check />} disabled={same} busy={busy}>
            Save
          </Button>
        </div>
      </form>
    </motion.div>
  );
}
