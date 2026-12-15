import { Check, Copy } from 'lucide-react';
import { useCopy } from '#src/ui/copy.ts';

/** A task's number in its own title line: a click copies it. The icon shows in the T's place, so it takes no room and nothing moves. */
export function TaskNumber({ id }: { id: number }) {
  const { copied, copy } = useCopy();
  const number = `T${id}`;
  const label = copied ? 'Copied' : `Copy ${number}`;
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={() => copy(number, number)}
      className={`group/number mr-0.5 -ml-1 inline-flex h-6 items-center rounded-md px-1 font-normal outline-none hover:bg-hover hover:text-fg focus-visible:bg-hover focus-visible:text-fg ${copied ? 'bg-hover text-fg' : 'text-muted'}`}
    >
      <span className="relative">
        <span className={copied ? 'opacity-0' : 'group-hover/number:opacity-0 group-focus-visible/number:opacity-0'}>T</span>
        <span
          className={`absolute inset-y-0 right-0.5 flex items-center ${copied ? '' : 'opacity-0 group-hover/number:opacity-100 group-focus-visible/number:opacity-100'}`}
        >
          {copied ? <Check size={11} className="text-success" /> : <Copy size={11} />}
        </span>
      </span>
      {id}
    </button>
  );
}
