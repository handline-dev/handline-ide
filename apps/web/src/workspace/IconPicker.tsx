// A workspace's icon: its letter or a line icon, on one of the six tints; the daemon keeps it, so every device draws the same.
import { useRead } from '@handline/app-data';
import type { SettingValue } from '@handline/client';
import {
  Book,
  Bot,
  Boxes,
  Brush,
  Code,
  Database,
  FlaskConical,
  Gamepad2,
  Globe,
  Hammer,
  Heart,
  ImagePlus,
  Layers,
  Rocket,
  Server,
  Smartphone,
  Sparkles,
  Star,
  Terminal,
} from 'lucide-react';
import { useEffect, useRef, useState, useSyncExternalStore, type ChangeEvent, type DragEvent, type ReactElement } from 'react';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { Popover } from '#src/ui/Popover.tsx';
import { iconFromFile, isImageIcon } from '#src/workspace/iconImage.ts';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** The names the daemon keeps, in the picker's order. */
export const ICONS = {
  code: Code,
  terminal: Terminal,
  globe: Globe,
  server: Server,
  database: Database,
  phone: Smartphone,
  rocket: Rocket,
  boxes: Boxes,
  layers: Layers,
  book: Book,
  brush: Brush,
  flask: FlaskConical,
  game: Gamepad2,
  hammer: Hammer,
  heart: Heart,
  star: Star,
  sparkles: Sparkles,
  bot: Bot,
} as const;
type IconName = keyof typeof ICONS;

export const TINTS = ['bg-series-1', 'bg-series-2', 'bg-series-3', 'bg-series-4', 'bg-series-5', 'bg-series-6'] as const;

/** With no tint kept, the colour follows the key's number, so a rename keeps it and workspaces made one after another differ. */
export const tintOf = (key: string) => {
  const n = Number(/\d+$/.exec(key)?.[0] ?? [...key].reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 7));
  return n % TINTS.length;
};

/** The workspace's kept look: its icon component or uploaded image (neither for the letter) and its tint's index. */
export function useLook(ws: string) {
  const w = useRead('workspaces.list', {}).data?.workspaces.find((x) => x.key === ws);
  const icon = w?.icon && w.icon in ICONS ? ICONS[w.icon as IconName] : undefined;
  const image = isImageIcon(w?.icon) ? w?.icon : undefined;
  return { name: w?.name ?? '', iconName: w?.icon || undefined, icon, image, tint: w?.tint ?? tintOf(ws) };
}

// "Change icon…" in a workspace's menu opens its page with the picker open.
let asked: string | null = null;
const subs = new Set<() => void>();
export const askIcon = (ws: string | null) => {
  asked = ws;
  subs.forEach((f) => f());
};
const useAsked = () =>
  useSyncExternalStore(
    (f) => {
      subs.add(f);
      return () => void subs.delete(f);
    },
    () => asked,
  );

export function IconPicker({ ws, trigger }: { ws: string; trigger: ReactElement }) {
  const look = useLook(ws);
  const set = useSetOne();
  const [open, setOpen] = useState(false);
  const wanted = useAsked() === ws;
  // A "Change icon…" ask is taken once, by the first picker of that workspace to mount: it opens (set while rendering) and clears the ask.
  if (wanted && !open) setOpen(true);
  useEffect(() => {
    if (wanted) askIcon(null);
  }, [wanted]);
  const save = <K extends 'icon' | 'tint'>(key: K, value: SettingValue<K>) => {
    if (look.name) set.setAsync(key, value, { workspace: look.name }).catch((e: unknown) => toastFailed('Did not change', e));
  };
  const file = useRef<HTMLInputElement>(null);
  const upload = (f: File | undefined) => {
    if (f)
      iconFromFile(f).then(
        (icon) => save('icon', icon),
        (e: unknown) => toastFailed('Did not change', e),
      );
  };
  const onDrop = (e: DragEvent) => {
    e.preventDefault();
    upload(e.dataTransfer.files[0]);
  };
  const onFile = (e: ChangeEvent<HTMLInputElement>) => {
    upload(e.target.files?.[0]);
    e.target.value = '';
  };
  const cell = 'flex size-7 items-center justify-center rounded-md outline-none hover:bg-hover focus-visible:bg-hover';
  const Tint = TINTS[look.tint];
  return (
    <Popover trigger={trigger} open={open} onOpenChange={setOpen}>
      <div className="flex w-56 flex-col gap-3" onDragOver={(e) => e.preventDefault()} onDrop={onDrop}>
        <div className="grid grid-cols-7 gap-1">
          <button
            type="button"
            aria-label="Letter"
            aria-pressed={!look.iconName}
            onClick={() => save('icon', '')}
            className={`${cell} ${look.iconName ? '' : 'bg-selected'}`}
          >
            <span className={`${Tint} flex size-4 items-center justify-center rounded-sm text-xs font-semibold text-bg`}>
              {look.name.slice(0, 1).toUpperCase()}
            </span>
          </button>
          {Object.entries(ICONS).map(([k, I]) => (
            <button
              key={k}
              type="button"
              aria-label={k}
              aria-pressed={look.iconName === k}
              onClick={() => save('icon', k)}
              className={`${cell} ${look.iconName === k ? 'bg-selected' : ''}`}
            >
              <I size={14} />
            </button>
          ))}
          <button
            type="button"
            aria-label="Upload image"
            aria-pressed={!!look.image}
            onClick={() => file.current?.click()}
            className={`${cell} ${look.image ? 'bg-selected' : ''}`}
          >
            {look.image ? <img src={look.image} alt="" className="size-4 rounded-sm" /> : <ImagePlus size={14} />}
          </button>
          <input ref={file} type="file" accept="image/*" hidden onChange={onFile} />
        </div>
        <div className="flex gap-2 border-t border-border pt-3">
          {TINTS.map((t, i) => (
            <button
              key={t}
              type="button"
              aria-label={`Colour ${i + 1}`}
              aria-pressed={!look.image && look.tint === i}
              onClick={() => save('tint', i)}
              className={`flex size-6 items-center justify-center rounded-full ${t}`}
            >
              {!look.image && look.tint === i && <span className="size-2 rounded-full bg-bg" />}
            </button>
          ))}
        </div>
      </div>
    </Popover>
  );
}
