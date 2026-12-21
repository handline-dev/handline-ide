// A board, an easel or a screen clicked in an office: what hangs on it, who hung it and when, each opened the app's way; Add hangs a
// link, a page of the app, a file or a picture, a screen's or an easel's one thing by one field (HangField.tsx); its hanger or the founder takes one down; the founder's Lock and "Shared with the team".
// On a phone it only shows and opens.
import { useKept } from '@handline/app-react';
import { useReadAttachment } from '@handline/app-data';
import { AppWindow, Check, Eye, File, Image, Link2, Lock, Plus, X, type LucideIcon } from 'lucide-react';
import { useRef, useState, type ChangeEvent, type FormEvent, type ReactNode } from 'react';
import { useOpenable } from '#src/layout/openable.tsx';
import { PicturesViewer, saveAttachment } from '#src/chat/MessageImages.tsx';
import { agoOrDate } from '@handline/app-core/shared';
import { labelOf } from '#src/town/arrange.ts';
import { HangField } from '#src/town/HangField.tsx';
import type { OfficeLayout } from '#src/town/offer.ts';
import { holdsOf, mostOf, pageTabOf, PICTURES, titleOf, whyNotRef, type Pin, type PinKind } from '#src/town/pins.ts';
import type { Hanging } from '#src/town/useHang.ts';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';
import { useLayer } from '#src/ui/layers.tsx';

type Piece = OfficeLayout['pieces'][number];

/** Each kind's name and icon. */
export const KIND: Record<PinKind, { label: string; icon: LucideIcon }> = {
  link: { label: 'Link', icon: Link2 },
  page: { label: 'App page', icon: AppWindow },
  file: { label: 'File', icon: File },
  picture: { label: 'Picture', icon: Image },
};

export type Viewer = {
  /** Who is looking: the key the daemon records their pins under. */
  me: string;
  owner: boolean;
  /** May hang and take down (the office's rules); false on a phone, which only shows. */
  hangs: boolean;
  /** A key's name as the team knows it. */
  nameOf: (key: string) => string;
};

/** The pins of `piece` and what may be done with them. */
export function HangPanel({ piece, viewer, h, onClose }: { piece: Piece; viewer: Viewer; h: Hanging; onClose: () => void }) {
  const [adding, setAdding] = useKept<'link' | 'page' | 'one' | null>(`hang:adding:${piece.kind}`, null);
  const files = useRef<HTMLInputElement>(null);
  const [fileKind, setFileKind] = useState<'file' | 'picture'>('file');
  const pins = piece.pins ?? [];
  const most = mostOf(piece.kind);
  const holds = holdsOf(piece.kind);
  const canAdd = viewer.hangs && pins.length < most && holds.length > 0;
  useLayer({ close: () => (adding ? setAdding(null) : onClose()) });
  const picked = (e: ChangeEvent<HTMLInputElement>) => {
    const f = e.currentTarget.files?.[0];
    e.currentTarget.value = '';
    if (f) void h.hangFile(piece.id, fileKind, f);
  };
  const add = (kind: PinKind) => {
    if (kind === 'link' || kind === 'page') return setAdding(kind);
    setFileKind(kind);
    const input = files.current;
    if (!input) return;
    // Set here, not in render: the chooser opens before React draws the new kind.
    input.accept = kind === 'picture' ? PICTURES.join() : '';
    input.click();
  };
  return (
    <div data-no-walk className="flex w-80 flex-col rounded-lg border border-border bg-bg text-sm">
      <div className="flex items-center gap-2 py-2 pr-2 pl-3">
        <span className="font-medium">{labelOf(piece.kind)}</span>
        <span className="text-muted">{`${pins.length} of ${most}`}</span>
        <span className="flex-1" />
        {canAdd && most === 1 && !adding && (
          <Button size="sm" variant="primary" icon={<Plus />} onClick={() => setAdding('one')}>
            Add
          </Button>
        )}
        {canAdd && most > 1 && (
          <Menu
            align="end"
            trigger={
              <Button size="sm" variant="primary" icon={<Plus />} busy={h.uploading}>
                Add
              </Button>
            }
          >
            {holds.map((k) => {
              const { label, icon: Icon } = KIND[k];
              return (
                <MenuItem key={k} icon={<Icon size={14} />} onClick={() => add(k)}>
                  {label}
                </MenuItem>
              );
            })}
          </Menu>
        )}
        <IconButton label="Close" onClick={onClose}>
          <X size={14} />
        </IconButton>
      </div>
      <input ref={files} type="file" hidden onChange={picked} />
      {adding === 'one' && canAdd && (
        <div className="border-t border-border p-3">
          <HangField
            takes={holds}
            keep={`hang:${piece.kind}`}
            onHang={([thing]) => h.hangOn(piece.id, thing)}
            onDone={() => setAdding(null)}
          />
        </div>
      )}
      {adding && adding !== 'one' && (
        <AddRef
          key={adding}
          kind={adding}
          onHang={(ref, title) => h.hang(piece.id, { kind: adding, ref, ...(title ? { title } : {}) })}
          sending={(ref) => h.hanging(piece.id, ref)}
          onDone={() => setAdding(null)}
        />
      )}
      {pins.map((p) => (
        <PinRow key={p.id} pin={p} viewer={viewer} onDown={() => void h.unhang(piece.id, p.id)} />
      ))}
      {viewer.owner && viewer.hangs && (
        <>
          <Switch icon={<Lock size={14} />} label="Lock" on={piece.lock === true} onChange={(on) => void h.lock(piece.id, on)} />
          {most > 1 && (
            <Switch
              icon={<Eye size={14} />}
              label="Shared with the team"
              on={piece.shared === true}
              onChange={(on) => void h.share(piece.id, on)}
            />
          )}
        </>
      )}
    </div>
  );
}

/** A link or a page of the app to hang: its address and a title. */
function AddRef({
  kind,
  onHang,
  onDone,
  sending: sendingRef,
}: {
  kind: 'link' | 'page';
  onHang: (ref: string, title: string) => Promise<boolean>;
  onDone: () => void;
  /** Whether a hang of this address is on its way (the office change's own pending). */
  sending: (ref: string) => boolean;
}) {
  const [ref, setRef, dropRef] = useKept(`hang:${kind}:ref`, '');
  const [title, setTitle, dropTitle] = useKept(`hang:${kind}:title`, '');
  const done = () => {
    dropRef();
    dropTitle();
    onDone();
  };
  // The address sent, so the button stays busy while it is on its way whatever the field holds meanwhile.
  const [sent, setSent] = useState<string | null>(null);
  const sending = sent !== null && sendingRef(sent);
  const why = ref.trim() ? whyNotRef(kind, ref) : null;
  const submit = async () => {
    if (!ref.trim() || why || sending) return;
    setSent(ref.trim());
    const ok = await onHang(ref.trim(), title.trim());
    if (ok) done();
  };
  const send = (e: FormEvent) => {
    e.preventDefault();
    void submit();
  };
  return (
    <form className="flex flex-col gap-1.5 border-t border-border px-3 py-2" onSubmit={send}>
      <Input
        autoFocus
        value={ref}
        onChange={(e) => setRef(e.target.value)}
        placeholder={kind === 'link' ? 'https://' : '/tasks/12'}
        aria-label={KIND[kind].label}
      />
      {why && <span className="text-xs text-danger">{why}</span>}
      <div className="flex gap-1.5">
        <Input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Title" aria-label="Title" className="flex-1" />
        <Button type="submit" size="sm" variant="primary" icon={<Check />} busy={sending} disabled={!ref.trim() || !!why}>
          Hang
        </Button>
      </div>
    </form>
  );
}

/** One thing hung: its kind, its title, who hung it and when; a click opens it, × takes it down. */
function PinRow({ pin, viewer, onDown }: { pin: Pin; viewer: Viewer; onDown: () => void }) {
  const { icon: Icon } = KIND[pin.kind];
  const title = titleOf(pin);
  const tab = pageTabOf(pin);
  const open = useOpenable(tab);
  const read = useReadAttachment();
  const [viewing, setViewing] = useState(false);
  const opens = tab ? open : { onClick: () => (pin.kind === 'picture' ? setViewing(true) : void saveAttachment(read)(pin.ref, title)) };
  const who = pin.by === viewer.me ? 'You' : viewer.nameOf(pin.by);
  return (
    <div className="flex items-center gap-2 border-t border-border py-1.5 pr-2 pl-3">
      <Icon size={14} className="shrink-0 text-muted" />
      <button type="button" {...opens} className="group flex min-w-0 flex-1 cursor-pointer flex-col items-start text-left outline-none">
        <span className="w-full truncate group-hover:underline group-focus-visible:underline">{title}</span>
        <span className="text-xs text-muted">{`${who} · ${agoOrDate(pin.at)}`}</span>
      </button>
      {viewer.hangs && (viewer.owner || pin.by === viewer.me) && (
        <IconButton label="Take down" onClick={onDown}>
          <X size={14} />
        </IconButton>
      )}
      {viewing && <PicturesViewer pictures={[{ id: pin.ref, name: title }]} open={pin.ref} onClose={() => setViewing(false)} />}
    </div>
  );
}

function Switch({ icon, label, on, onChange }: { icon: ReactNode; label: string; on: boolean; onChange: (on: boolean) => void }) {
  return (
    <div className="flex items-center gap-2 border-t border-border py-2 pr-3 pl-3">
      <span className="text-muted">{icon}</span>
      <span className="flex-1">{label}</span>
      <Toggle on={on} label={label} onChange={onChange} />
    </div>
  );
}
