// A secret's value box, the same in a secret ask and in Settings › Secrets: pasted or typed, or read from a file picked or dropped on
// it. Once in, it shows only a key-file icon and the name, or dots, with the size and an X; never the value.
import { CloudUpload, File as FileIcon, FileKey, X } from 'lucide-react';
import { useId, useRef, useState, type ChangeEvent, type ClipboardEvent, type KeyboardEvent } from 'react';
import { claimDrop, useDropTarget } from '#src/ui/dropTarget.tsx';
import { carriesFiles } from '#src/ui/fileDrop.tsx';
import { Input, control } from '#src/ui/Field.tsx';
import { bytesText } from '@handline/app-core/shared';
import { acceptFor, readSecretFile } from '#src/ui/secretFile.ts';

/** `file`: the file's name it came from, '' when it was pasted, undefined while it is being typed. */
export type SecretInput = { value: string; file?: string };

const DOTS = '••••••••••••';
const EDGE = 'border-dashed border-accent! bg-accent/10 text-accent!';

export function SecretValue({
  name,
  input,
  set,
  placeholder = 'Paste value',
  onKeyDown,
  className = '',
}: {
  /** The secret's name: the box's label, and the picker's first filter. */
  name: string;
  input: SecretInput;
  set: (input: SecretInput) => void;
  placeholder?: string;
  onKeyDown?: (e: KeyboardEvent<HTMLElement>) => void;
  className?: string;
}) {
  const picker = useRef<HTMLInputElement>(null);
  const [error, setError] = useState<string>();
  const errorId = useId();
  const clearButton = useRef<HTMLButtonElement>(null);
  // The input gives way to the held row: the keys stay in the box, on its X.
  const hold = (next: SecretInput) => {
    set(next);
    requestAnimationFrame(() => clearButton.current?.focus());
  };
  const take = async (f: File | undefined) => {
    if (!f) return;
    const read = await readSecretFile(f);
    if ('error' in read) return setError(read.error);
    setError(undefined);
    hold({ value: read.value, file: f.name });
  };
  const drop = useDropTarget({
    accepts: carriesFiles,
    dropEffect: 'copy',
    onDrop: (e) => {
      claimDrop(e);
      void take(e.dataTransfer.files[0]);
    },
  });
  const paste = (e: ClipboardEvent<HTMLInputElement>) => {
    const text = e.clipboardData.getData('text');
    if (!text) return;
    e.preventDefault();
    setError(undefined);
    hold({ value: text, file: '' });
  };
  const picked = (e: ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    e.target.value = '';
    void take(f);
  };
  const held = input.value && input.file !== undefined;
  const edge = error ? 'border-danger!' : '';
  return (
    <span className={`relative flex min-w-0 flex-col gap-1 ${className}`} {...drop.handlers} onKeyDown={onKeyDown}>
      {drop.over ? (
        <span className={`${control} ${EDGE} flex items-center justify-center gap-1.5`}>
          <CloudUpload size={14} aria-hidden />
          Drop file
        </span>
      ) : held ? (
        <span className={`${control} flex items-center gap-2`}>
          {input.file ? (
            <>
              <FileKey size={14} aria-hidden className="shrink-0 text-accent" />
              <span className="min-w-0 flex-1 truncate" title={input.file}>
                {input.file}
              </span>
            </>
          ) : (
            <span className="min-w-0 flex-1 truncate tracking-widest" aria-label="Pasted value">
              {DOTS}
            </span>
          )}
          <span className="shrink-0 text-xs text-muted tabular-nums">{bytesText(new Blob([input.value]).size)}</span>
          <button
            ref={clearButton}
            type="button"
            aria-label="Clear"
            className="shrink-0 rounded text-muted hover:text-fg"
            onClick={() => set({ value: '' })}
          >
            <X size={14} />
          </button>
        </span>
      ) : (
        <span className="relative">
          <Input
            type="password"
            autoComplete="off"
            aria-label={`${name || 'Secret'} value`}
            aria-invalid={!!error}
            aria-describedby={error ? errorId : undefined}
            placeholder={placeholder}
            value={input.value}
            className={`pr-8 ${edge}`}
            onChange={(e) => set({ value: e.target.value })}
            onPaste={paste}
          />
          <button
            type="button"
            aria-label="From a file"
            title="From a file"
            onClick={() => picker.current?.click()}
            className="absolute top-1/2 right-1.5 flex size-6 -translate-y-1/2 items-center justify-center rounded text-muted hover:text-fg"
          >
            <FileIcon size={14} />
          </button>
        </span>
      )}
      {error && !drop.over && (
        <span id={errorId} className="text-right text-xs text-danger">
          {error}
        </span>
      )}
      <input ref={picker} type="file" hidden accept={acceptFor(name)} onChange={picked} />
    </span>
  );
}
