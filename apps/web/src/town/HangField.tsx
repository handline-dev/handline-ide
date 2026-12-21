// What to hang, in one field: a link or a page of the app pasted or typed, its kind never asked, or a file chosen or pasted, which hangs
// at once. In the panel an office's floor opens (HangHere.tsx) and in an empty screen's or easel's (HangPanel.tsx).
import { useKept } from '@handline/app-react';
import { Check, File as FileIcon } from 'lucide-react';
import { useRef, useState, type ChangeEvent, type ClipboardEvent, type FormEvent } from 'react';
import { PICTURES, refOf, type PinKind } from '#src/town/pins.ts';
import { kindOfThing, type Thing } from '#src/town/useHang.ts';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';

/** `takes`: the kinds that hang here. `several`: more than one file at a time. `keep`: what the typed address is kept under till it hangs. `onHang`: whether they hang now; what was typed stays when not. */
export function HangField({
  takes,
  several = false,
  keep,
  onHang,
  onDone,
}: {
  takes: readonly PinKind[];
  several?: boolean;
  keep: string;
  onHang: (things: Thing[]) => Promise<boolean>;
  onDone: () => void;
}) {
  const links = takes.includes('link');
  const files = takes.includes('picture');
  const chooser = useRef<HTMLInputElement>(null);
  const [typed, setTyped, dropTyped] = useKept(keep, '');
  const [why, setWhy] = useState<string | null>(null);
  // What is being hung: a file's upload and the change that hangs it are one to whoever waits, so no one write's pending spans it.
  const [going, setGoing] = useState<'typed' | 'file' | null>(null);
  const hang = async (what: 'typed' | 'file', things: Thing[]) => {
    if (going || !things.length) return;
    setGoing(what);
    const ok = await onHang(things);
    setGoing(null);
    if (!ok) return;
    if (what === 'typed') dropTyped();
    onDone();
  };
  const send = (e: FormEvent) => {
    e.preventDefault();
    if (!typed.trim()) return;
    const pin = refOf(typed);
    if (pin) void hang('typed', [pin]);
    else setWhy(typed.trim().startsWith('/') ? 'A page such as /tasks/12' : 'A link such as example.com');
  };
  const hangFiles = (chosen: File[]) => {
    const taken = chosen.filter((f) => takes.includes(kindOfThing(f))).slice(0, several ? undefined : 1);
    if (chosen.length && !taken.length) setWhy('A picture only');
    void hang('file', taken);
  };
  const type = (e: ChangeEvent<HTMLInputElement>) => {
    setTyped(e.target.value);
    setWhy(null);
  };
  const choose = (e: ChangeEvent<HTMLInputElement>) => {
    const chosen = [...(e.currentTarget.files ?? [])];
    e.currentTarget.value = '';
    hangFiles(chosen);
  };
  const paste = (e: ClipboardEvent) => {
    if (!files || !e.clipboardData.files.length) return;
    e.preventDefault();
    hangFiles([...e.clipboardData.files]);
  };
  return (
    <form className="flex flex-col gap-2" onSubmit={send}>
      <Input
        autoFocus
        // An easel's holds no address: it is there for a picture to be pasted in.
        readOnly={!links}
        value={links ? typed : ''}
        onChange={type}
        // What was left there last goes with the next paste.
        onFocus={(e) => e.currentTarget.select()}
        onPaste={paste}
        placeholder={links ? 'Paste a link' : 'Paste a picture'}
        aria-label={links ? 'Link' : 'Picture'}
      />
      {why && <span className="text-xs text-danger">{why}</span>}
      <div className="flex justify-between">
        {files && (
          <>
            <Button icon={<FileIcon />} busy={going === 'file'} onClick={() => chooser.current?.click()}>
              Choose file
            </Button>
            <input
              ref={chooser}
              type="file"
              hidden
              multiple={several}
              accept={takes.includes('file') ? undefined : PICTURES.join()}
              onChange={choose}
            />
          </>
        )}
        {links && (
          <Button type="submit" variant="primary" className="ml-auto" icon={<Check />} busy={going === 'typed'} disabled={!typed.trim()}>
            Hang
          </Button>
        )}
      </div>
    </form>
  );
}
