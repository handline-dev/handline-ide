import { textDiff, type TextLine, agoOrDate } from '@handline/app-core/shared';
import { useNameOf } from '@handline/app-data';
import { useState } from 'react';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';

/** One version of a text: its words in full, when it was written and by whom. */
export interface Version {
  text: string;
  at: string;
  by: string;
}

const labelOf = (v: Version, nameOf: (key: string) => string) => `${agoOrDate(v.at)} · ${nameOf(v.by)}`;

/** A change as text to read: added lines tinted with a bar, removed ones struck through. */
function ProseDiff({ lines }: { lines: TextLine[] }) {
  return (
    <div className="flex flex-col gap-1 leading-6">
      {lines.map((l, k) => (
        <p
          key={k}
          className={`border-l-2 pl-3 whitespace-pre-wrap ${
            l.kind === 'add'
              ? 'border-success bg-success/10'
              : l.kind === 'del'
                ? 'border-transparent text-muted line-through'
                : 'border-transparent'
          }`}
        >
          {l.text || ' '}
        </p>
      ))}
    </div>
  );
}

function History({ versions }: { versions: Version[] }) {
  const nameOf = useNameOf();
  // Each version but the first, newest first; picked, its change from the one before. One change opens straight away.
  const [pick, setPick] = useState(versions.length - 1);
  const changes = versions
    .map((_, k) => k)
    .slice(1)
    .reverse();
  return (
    <div className="flex max-h-96 flex-col gap-4 overflow-y-auto pr-1 pb-4 text-sm">
      {changes.length > 1 && (
        <div className="flex flex-col border-b border-border pb-2">
          {changes.map((k) => (
            <button
              key={k}
              type="button"
              onClick={() => setPick(k)}
              aria-pressed={k === pick}
              className={`rounded-md px-2 py-1 text-left ${k === pick ? 'bg-hover font-medium text-fg' : 'text-muted hover:text-fg'}`}
            >
              {labelOf(versions[k], nameOf)}
            </button>
          ))}
        </div>
      )}
      {changes.length === 1 && <span className="text-xs text-muted">{labelOf(versions[pick], nameOf)}</span>}
      <ProseDiff lines={textDiff(versions[pick - 1].text, versions[pick].text)} />
    </div>
  );
}

/** The history of an edited text in a window of its own: each change, newest first, drawn as text with what was added and removed. */
export function showHistory(title: string, versions: Version[]) {
  void openModal((close) => (
    <ModalFrame title={title} onClose={() => close()}>
      <History versions={versions} />
    </ModalFrame>
  ));
}
