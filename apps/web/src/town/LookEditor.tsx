// The look editor: one window to put a person's look together from its parts, a head, the kind of top and its colour, and the colour of
// its trousers, beside the person as Town draws it. Nothing is kept until Done. An agent's opens from its right-click menu (AgentMenu.tsx), the founder's from a
// click on it (MyLook.tsx).
import type { AgentLook } from '@handline/client';
import { Check, Dices } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { clothed, headed, OWN_URL, worn } from '#src/town/dress.ts';
import { BOTTOMS, OWN, PEOPLE, TOPS, lookKey } from '@handline/app-core/look';
import { dressedIn } from '#src/town/look.ts';
import { LOOK_BACK } from '#src/town/palette.ts';
import { founderPose, type Facing } from '#src/town/poses.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { guarded } from '#src/ui/guard.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { Segmented } from '#src/ui/Segmented.tsx';

type Part = 'head' | 'top' | 'bottom';
const PARTS: readonly Part[] = ['head', 'top', 'bottom'];
/** The kinds of top offered, the sweater every person wears first; a job's outfit an agent wears already is kept till another is picked. */
const SWEATER = 'sweater';
const TOP_KINDS = [SWEATER, 'hoodie', 'shirt', 'jacket', 'tee'];
const KIND_WORD: Record<string, string> = { tee: 'T-shirt' };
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

/** Opens the editor on `look`; `founder`: with the founder's own head to pick too. `save` keeps what Done picked; the window waits for it. */
export function editLook({
  title,
  look,
  founder = false,
  save,
}: {
  title: string;
  look: AgentLook;
  founder?: boolean;
  save: (look: AgentLook) => Promise<unknown>;
}) {
  const g = guarded(save);
  const heads = [...(founder ? [OWN.head] : []), ...PEOPLE.map((p) => p.head)];
  return openModal<void>((close) => <LookEditor {...{ title, heads, save }} was={look} save={g.run!} close={close} />, g.options);
}

const anyOf = <T,>(all: readonly T[]): T => all[Math.floor(Math.random() * all.length)];

function LookEditor({
  title,
  heads,
  was,
  save,
  close,
}: {
  title: string;
  heads: readonly string[];
  was: AgentLook;
  save: (look: AgentLook) => Promise<unknown>;
  close: () => void;
}) {
  const [look, setLook] = useState(was);
  const [part, setPart] = useState<Part>('head');
  const [side, setSide] = useState<Side>('front');
  const call = useAction();
  const roll = () => {
    const [head, top, bottom, kind] = [anyOf(heads), anyOf(COLOURS.top)[0], anyOf(COLOURS.bottom)[0], anyOf(TOP_KINDS)];
    setLook(dressedIn({ head, top, bottom }, { kind, skin: look.skin }));
  };
  const pick = (value: string) => setLook(dressedIn({ ...look, [part]: value }, look));
  const wear = (kind: string) => setLook(dressedIn(look, { kind, skin: look.skin }));
  const done = () => (lookKey(look) === lookKey(was) ? close() : void call.go(() => save(look)).then((ok) => ok && close()));
  return (
    <ModalFrame
      title={title}
      size="xl"
      onClose={close}
      footer={
        <Button variant="primary" icon={<Check />} autoFocus busy={call.busy} onClick={done}>
          Done
        </Button>
      }
    >
      <div className="flex flex-wrap gap-4" inert={call.busy}>
        <div className="flex grow basis-56 flex-col items-center gap-3">
          <div className="flex w-full flex-1 items-center justify-center rounded-md" style={{ background: LOOK_BACK }}>
            <Preview look={look} facing={FACING[side]} />
          </div>
          <div className="flex items-center gap-2">
            <Segmented label="Side" value={side} options={SIDES} word={word} onChange={setSide} />
            <IconButton label="Random look" onClick={roll}>
              <Dices size={16} />
            </IconButton>
          </div>
        </div>
        <div className="flex min-w-0 basis-94 flex-col gap-3">
          <Segmented label="Part" value={part} options={PARTS} word={word} onChange={setPart} />
          {part === 'top' && look.head !== OWN.head && (
            <div role="group" aria-label="Kind" className="flex flex-wrap gap-1 border-b border-border pb-3">
              {TOP_KINDS.map((k) => (
                <Choice
                  key={k}
                  name={k}
                  label={KIND_WORD[k]}
                  on={k === (look.kind ?? SWEATER)}
                  onPick={wear}
                  picture={<Torso look={dressedIn(look, { kind: k, skin: look.skin })} />}
                />
              ))}
            </div>
          )}
          <div role="group" aria-label={word(part)} className="flex min-h-96 flex-wrap content-start gap-1">
            {part === 'head'
              ? heads.map((h) => <Choice key={h} name={h} on={h === look.head} onPick={pick} picture={<Head head={h} />} />)
              : COLOURS[part].map(([name, colour]) => (
                  <Choice key={name} name={name} on={name === look[part]} onPick={pick} picture={<Swatch colour={colour} />} />
                ))}
          </div>
        </div>
      </div>
    </ModalFrame>
  );
}

function Choice({
  name,
  label = word(name),
  on,
  onPick,
  picture,
}: {
  name: string;
  label?: string;
  on: boolean;
  onPick: (name: string) => void;
  picture: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      aria-pressed={on}
      onClick={() => onPick(name)}
      className="flex w-18 items-center justify-center rounded-md p-1 outline-accent hover:bg-hover focus-visible:bg-hover focus-visible:outline aria-pressed:outline-2"
    >
      {picture}
    </button>
  );
}

const Swatch = ({ colour }: { colour: string }) => (
  <span className="my-2 size-12 rounded-full border border-border" style={{ background: colour }} />
);

/** The part of a head's 48x56 cell any head is in, in its pixels; and the founder's own head in its figure's cell. */
const HEAD = { x: 8, y: 12, w: 32, h: 42 };
const OWN_HEAD = { x: 8, y: 14, w: 32, h: 32 };
/** Round its chin, its collar left out. */
const CHIN = 'polygon(0 0, 100% 0, 100% 93.75%, 71.875% 93.75%, 71.875% 100%, 37.5% 100%, 37.5% 93.75%, 0 93.75%)';
const HEAD_ZOOM = 2;

/** A head toward the viewer, in its own skin. */
function Head({ head }: { head: string }) {
  const own = head === OWN.head;
  const { x, y, w, h } = own ? OWN_HEAD : HEAD;
  return (
    <Crop
      make={own ? worn : headAlone}
      url={OWN_URL}
      look={{ ...OWN, head }}
      box={[x, y, w, h]}
      zoom={HEAD_ZOOM}
      className="self-start"
      clip={own ? CHIN : undefined}
    />
  );
}
const headAlone: typeof worn = (_url, look) => headed(look);

/** The rows over any standing head, left out of the preview. */
const ABOVE = 10;
const ZOOM = { wide: 5, narrow: 3 };

/** `look` standing, seen from its `facing`. */
function Preview({ look, facing }: { look: AgentLook; facing: Facing }) {
  const [cw, ch] = founderPose(look, facing, 0).sheet.cell;
  return <Figure look={look} facing={facing} box={[0, ABOVE, cw, ch - ABOVE]} zoom={useNarrow() ? ZOOM.narrow : ZOOM.wide} />;
}

/** The part of a standing person's cell its top is in, as [x, y, w, h]. */
const TORSO = [8, 41, 32, 22] as const;
const TORSO_ZOOM = 2;

/** `look`'s top, toward the viewer. */
const Torso = ({ look }: { look: AgentLook }) => <Figure look={look} facing="down" box={TORSO} zoom={TORSO_ZOOM} headless />;

/** The part `box` of `look`'s standing cell, seen from its `facing`, `headless` its body alone. */
function Figure({
  look,
  facing,
  box: [x, y, w, h],
  zoom,
  headless = false,
}: {
  look: AgentLook;
  facing: Facing;
  box: readonly number[];
  zoom: number;
  headless?: boolean;
}) {
  const { sheet, col, flip } = founderPose(look, facing, 0);
  return (
    <Crop make={headless ? clothed : worn} url={sheet.url} look={look} box={[col * sheet.cell[0] + x, y, w, h]} flip={flip} zoom={zoom} />
  );
}

/** The part `box` of the picture `make` (one of dress.ts) makes of the sheet at `url` for `look`; the last one drawn shows until it is. */
function Crop({
  make,
  url,
  look,
  box: [x, y, w, h],
  zoom,
  flip = false,
  clip,
  className,
}: {
  make: typeof worn;
  url: string;
  look: AgentLook;
  box: readonly number[];
  zoom: number;
  flip?: boolean;
  clip?: string;
  className?: string;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    let live = true;
    make(url, look).then(
      (img) => {
        const g = ref.current?.getContext('2d');
        if (!live || !g) return;
        g.setTransform(flip ? -1 : 1, 0, 0, 1, flip ? w : 0, 0);
        g.clearRect(0, 0, w, h);
        g.drawImage(img, x, y, w, h, 0, 0, w, h);
      },
      (e: unknown) => console.error('look preview', e),
    );
    return () => {
      live = false;
    };
  }, [make, url, look, flip, x, y, w, h]);
  const style = { width: w * zoom, height: h * zoom, imageRendering: 'pixelated', clipPath: clip } as const;
  return <canvas ref={ref} width={w} height={h} aria-hidden className={className} style={style} />;
}
