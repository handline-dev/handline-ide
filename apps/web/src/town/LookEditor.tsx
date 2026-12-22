// The look editor: one window to put a person's look together from its parts, a head and its skin, the kind of top and its colour, and
// the colour of its trousers, beside the person as Town draws it. Nothing is kept until Done. An agent's opens from its person's right-click menu (AgentMenu.tsx), the founder's from its own (MyLook.tsx).
import type { AgentLook } from '@handline/client';
import { useKept } from '@handline/app-react';
import { Check, Dices } from 'lucide-react';
import { useState } from 'react';
import { BOTTOMS, KINDS, OWN, PEOPLE, SKINS, TOPS, lookKey } from '@handline/app-core/look';
import { dressedIn } from '#src/town/look.ts';
import { Bust, Head, Preview } from '#src/town/LookPictures.tsx';
import { LOOK_BACK } from '#src/town/palette.ts';
import type { Facing } from '#src/town/poses.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { guarded } from '#src/ui/guard.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Input } from '#src/ui/Field.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';

type Part = 'head' | 'top' | 'bottom';
const PARTS: readonly Part[] = ['head', 'top', 'bottom'];
/** The title over a part's last row, where rows over it need one told apart from it. */
const PART_TITLE: Record<Part, string | undefined> = { head: 'Head', top: 'Colour', bottom: undefined };
/** The kinds of top anyone wears, the sweater first, which the dice pick from; every other kind is a job's. */
const SWEATER = 'sweater';
const EVERYDAY = [SWEATER, 'hoodie', 'shirt', 'jacket', 'tee'];
const TOP_KINDS = [...EVERYDAY, ...KINDS.filter((k) => !EVERYDAY.includes(k))];
const KIND_WORD: Record<string, string> = { tee: 'T-shirt', hivis: 'Safety vest', labcoat: 'Lab coat' };
type Side = 'front' | 'side' | 'back';
const SIDES: readonly Side[] = ['front', 'side', 'back'];
const FACING: Record<Side, Facing> = { front: 'down', side: 'right', back: 'up' };
const word = (s: string) => s[0].toUpperCase() + s.slice(1);

/** What trousers that leave the body's own colour are drawn in. */
const PLAIN = 0x484848;
const css = (rgb: number) => `#${rgb.toString(16).padStart(6, '0')}`;
/** The colours a part can be, by name, each as it is drawn where it is lightest. */
const swatches = (colours: typeof TOPS) => Object.entries(colours).map(([name, swaps]) => [name, css(swaps[0]?.[1] ?? PLAIN)] as const);
const COLOURS = { top: swatches(TOPS), bottom: swatches(BOTTOMS) };
/** The skins, the head's own first. */
const OWN_SKIN = 'own';
const SKIN_SWATCHES = [[OWN_SKIN, ''] as const, ...swatches(SKINS)];

/** Opens the editor on `look`; `founder`: with the founder's own head to pick too. `save` keeps what Done picked; the window waits for it. */
export function editLook({
  title,
  look,
  founder = false,
  save,
  name,
}: {
  title: string;
  look: AgentLook;
  founder?: boolean;
  save: (look: AgentLook) => Promise<unknown>;
  /** A name to change in the same window: Done keeps it with the look. */
  name?: { value: string; save: (name: string) => Promise<unknown> };
}) {
  const g = guarded(save);
  const heads = [...(founder ? [OWN.head] : []), ...PEOPLE.map((p) => p.head)];
  return openModal<void>((close) => <LookEditor {...{ title, heads, name }} was={look} save={g.run!} close={close} />, g.options);
}

const anyOf = <T,>(all: readonly T[]): T => all[Math.floor(Math.random() * all.length)];

function LookEditor({
  title,
  heads,
  was,
  save,
  name,
  close,
}: {
  title: string;
  heads: readonly string[];
  name?: { value: string; save: (name: string) => Promise<unknown> };
  was: AgentLook;
  save: (look: AgentLook) => Promise<unknown>;
  close: () => void;
}) {
  const [look, setLook] = useState(was);
  const [typed, setTyped] = useKept(`look-editor:name:${name?.value ?? ''}`, name?.value ?? '');
  const [part, setPart] = useState<Part>('head');
  const [side, setSide] = useState<Side>('front');
  const call = useAction();
  const own = look.head === OWN.head;
  const roll = () => {
    const [head, top, bottom, kind] = [anyOf(heads), anyOf(COLOURS.top)[0], anyOf(COLOURS.bottom)[0], anyOf(EVERYDAY)];
    setLook(dressedIn({ head, top, bottom }, { kind, skin: look.skin }));
  };
  const pick = (value: string) => setLook(dressedIn({ ...look, [part]: value }, look));
  const wear = (kind: string) => setLook(dressedIn(look, { kind, skin: look.skin }));
  const paint = (skin: string) => setLook(dressedIn(look, { kind: look.kind, skin: skin === OWN_SKIN ? undefined : skin }));
  const renamed = !!name && typed.trim() !== '' && typed.trim() !== name.value;
  const done = () =>
    !renamed && lookKey(look) === lookKey(was)
      ? close()
      : void call
          .go(async () => {
            if (renamed) await name.save(typed.trim());
            if (lookKey(look) !== lookKey(was)) await save(look);
          })
          .then((ok) => ok && close());
  return (
    <ModalFrame
      title={title}
      size="wide"
      onClose={close}
      footer={
        <Button variant="primary" icon={<Check />} autoFocus busy={call.busy} onClick={done}>
          Done
        </Button>
      }
    >
      <div className="@container">
        <div className="flex flex-wrap gap-4" inert={call.busy}>
          <div className="flex w-full flex-col items-center gap-3 @lg:w-56 @4xl:w-80">
            {name && <Input aria-label="Name" value={typed} maxLength={64} onChange={(e) => setTyped(e.target.value)} />}
            <div className="flex w-full flex-1 items-center justify-center rounded-md py-4" style={{ background: LOOK_BACK }}>
              <Preview look={look} facing={FACING[side]} />
            </div>
            <div className="flex items-center gap-2">
              <Segmented label="Side" value={side} options={SIDES} word={word} onChange={setSide} />
              <IconButton label="Random look" onClick={roll}>
                <Dices size={16} />
              </IconButton>
            </div>
          </div>
          <div className="flex min-h-96 min-w-0 flex-1 basis-80 flex-col gap-3">
            <Segmented label="Part" value={part} options={PARTS} word={word} onChange={setPart} />
            {part === 'head' && !own && (
              <div className="border-b border-border pb-3">
                <Group title="Skin">
                  {SKIN_SWATCHES.map(([name, colour]) => (
                    <Choice
                      key={name}
                      name={name}
                      on={name === (look.skin ?? OWN_SKIN)}
                      onPick={paint}
                      picture={<Swatch colour={colour} />}
                      round
                    />
                  ))}
                </Group>
              </div>
            )}
            {part === 'top' && !own && (
              <div role="group" aria-label="Kind" className="flex flex-wrap gap-1 border-b border-border pb-3">
                {TOP_KINDS.map((k) => (
                  <Choice
                    key={k}
                    name={k}
                    label={KIND_WORD[k]}
                    on={k === (look.kind ?? SWEATER)}
                    onPick={wear}
                    picture={<Bust look={dressedIn(look, { kind: k, skin: look.skin })} />}
                  />
                ))}
              </div>
            )}
            <Group label={word(part)} title={own ? undefined : PART_TITLE[part]}>
              {part === 'head'
                ? heads.map((h) => (
                    <Choice key={h} name={h} on={h === look.head} onPick={pick} picture={<Head look={{ ...look, head: h }} />} />
                  ))
                : COLOURS[part].map(([name, colour]) => (
                    <Choice key={name} name={name} on={name === look[part]} onPick={pick} picture={<Swatch colour={colour} />} round />
                  ))}
            </Group>
          </div>
        </div>
      </div>
    </ModalFrame>
  );
}

/** A row of choices under its small title, if it shows one. */
function Group({ title, label = title, children }: { title?: string; label?: string; children: React.ReactNode }) {
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-1">
      {title && <span className="text-xs text-muted">{title}</span>}
      <div className="flex flex-wrap content-start gap-1">{children}</div>
    </div>
  );
}

function Choice({
  name,
  label = word(name),
  on,
  onPick,
  picture,
  round = false,
}: {
  name: string;
  label?: string;
  on: boolean;
  onPick: (name: string) => void;
  picture: React.ReactNode;
  round?: boolean;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      aria-pressed={on}
      onClick={() => onPick(name)}
      className={`flex items-center justify-center p-1 outline-accent hover:bg-hover focus-visible:bg-hover focus-visible:outline aria-pressed:outline-2 ${round ? 'rounded-full' : 'w-15 rounded-md'}`}
    >
      {picture}
    </button>
  );
}

const Swatch = ({ colour }: { colour: string }) =>
  colour ? (
    <span className="size-10 rounded-full border border-border" style={{ background: colour }} />
  ) : (
    <span className="flex size-10 items-center justify-center rounded-full border border-border text-xs">Own</span>
  );
