// The Voice popover on Listen: the system voice or one of the ten natural presets (downloaded once per Mac, the picked chip filling a
// ring as it comes), and the speed. Choices apply at once and stick app-wide.
import { Popover as P } from '@base-ui/react/popover';
import { Check, Circle, CircleDot, Download, Play } from 'lucide-react';
import { useState, type RefObject } from 'react';
import { floatingSurface } from '#src/ui/Popover.tsx';
import { shell } from '#src/shell.ts';
import { listen, useNatural, useVoice, type Natural } from '#src/chat/voice/voice.ts';
import licence from '#src/chat/voice/natural-licence.txt?raw';

const GENERATED = 'Natural voice · computer-generated'; // copy-ok: the licence asks for these words
const SPEEDS = [0.8, 1, 1.2, 1.5];
const MB = (bytes: number) => Math.round(bytes / 1e6);
const MODEL_MB = 129;
export type Preset = Exclude<Natural['voice'], 'system'>;
const NAMES: Record<Preset, string> = {
  F1: 'Ava',
  F2: 'Mia',
  F3: 'Nora',
  F4: 'Ruby',
  F5: 'Zoe',
  M1: 'Leo',
  M2: 'Max',
  M3: 'Owen',
  M4: 'Sam',
  M5: 'Theo',
};
const RING = { width: 'calc(100% - 1.5px)', height: 'calc(100% - 1.5px)' };
const SAMPLE = "Hi, I'll read your agents' messages like this."; // copy-ok: spoken, never shown

/** `anchor`: the Listen button it points at. */
export function VoicePicker({
  anchor,
  open,
  onOpenChange,
}: {
  anchor: RefObject<HTMLElement | null>;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const n = useNatural();
  const v = shell()?.voice;
  if (!n || !v) return null;
  return (
    <P.Root open={open} onOpenChange={(o) => onOpenChange(o)}>
      <P.Portal>
        <P.Positioner anchor={anchor} side="top" align="start" sideOffset={4} collisionPadding={8} className="z-50">
          <P.Popup className={`${floatingSurface} p-3 text-sm`}>
            <Body n={n} set={(p) => v.setNatural(p)} model={(w) => void v.naturalModel(w)} />
          </P.Popup>
        </P.Positioner>
      </P.Portal>
    </P.Root>
  );
}

type Set = (p: { voice?: Natural['voice']; speed?: number }) => Promise<unknown>;
type Model = (what: 'download' | 'cancel' | 'remove') => void;
/** The first-Listen modal's choice: a radio of the system voice and a preset, kept until it closes; one download covers every chip. */
export type Setup = { choice: Natural['voice']; choose: (v: Natural['voice']) => void };

export function Body({ n, set, model, setup }: { n: Natural; set: Set; model: Model; setup?: Setup }) {
  const voice = setup ? setup.choice : n.voice;
  const system = voice === 'system';
  const [asking, setAsking] = useState(false);
  const reader = useVoice();
  const pick = (p: Preset) => {
    setup?.choose(p);
    const ready = n.model.state === 'ready';
    if (setup && !ready) return;
    const saying = set({ voice: p });
    if (ready) {
      if (reader) saying.then(() => listen(reader, { id: 'voice-sample', who: NAMES[p], line: null }, SAMPLE)).catch(() => {}); // a sample that fails to play needs no notice: the pick itself stuck
      return;
    }
    if (n.model.state === 'downloading') return;
    if (n.agreed) model('download');
    else setAsking(true);
  };
  const agree = () => {
    setAsking(false);
    model('download');
  };
  if (asking)
    return (
      <div className="flex flex-col gap-2.5">
        <span className="font-medium text-muted">{GENERATED}</span>
        <pre className="max-h-80 w-176 max-w-(--available-width) overflow-auto font-mono text-xs whitespace-pre text-muted">{licence}</pre>
        <div className="flex justify-end gap-2">
          <button type="button" onClick={() => setAsking(false)} className="h-7 rounded-md border border-border px-2.5 hover:bg-hover">
            Cancel
          </button>
          <button type="button" onClick={agree} className="flex h-7 items-center gap-1.5 rounded-md bg-accent px-2.5 text-bg">
            <Download size={14} />
            Agree and download
          </button>
        </div>
      </div>
    );
  return (
    <div className={`flex flex-col gap-2.5 ${setup ? 'w-full' : 'w-88'}`}>
      {!setup && <span className="font-medium text-muted">Voice</span>}
      <button
        type="button"
        role={setup ? 'radio' : undefined}
        aria-checked={setup ? system : undefined}
        onClick={() => (setup ? setup.choose('system') : void set({ voice: 'system' }))}
        className={`flex h-8 items-center gap-1.5 rounded-md border px-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent ${system && !setup ? 'border-accent text-accent' : 'border-border text-fg'}`}
      >
        {setup ? <Radio on={system} /> : system && <Check size={14} />}
        <span className="flex-1">System voice</span>
        {setup && <span className="text-xs text-muted">Ready</span>}
      </button>
      {n.available && <NaturalPart n={n} voice={voice} pick={pick} model={model} setup={setup} />}
      <span className="font-medium text-muted">Speed</span>
      <div className="flex divide-x divide-border overflow-hidden rounded-md border border-border">
        {SPEEDS.map((s) => (
          <button
            key={s}
            type="button"
            onClick={() => void set({ speed: s })}
            className={`h-7 flex-1 text-xs tabular-nums outline-none focus-visible:ring-2 focus-visible:ring-accent ${n.speed === s ? 'bg-selected font-medium text-accent' : 'text-fg hover:bg-hover'}`}
          >
            {s}×
          </button>
        ))}
      </div>
    </div>
  );
}

function Radio({ on }: { on: boolean }) {
  return on ? <CircleDot size={14} className="shrink-0 text-accent" /> : <Circle size={14} className="shrink-0 text-muted" />;
}

function NaturalPart({
  n,
  voice,
  pick,
  model,
  setup,
}: {
  n: Natural;
  voice: Natural['voice'];
  pick: (p: Preset) => void;
  model: Model;
  setup?: Setup;
}) {
  const m = n.model;
  const note =
    m.state === 'downloading' && setup ? (
      `${MODEL_MB} MB · stays on this Mac`
    ) : m.state === 'downloading' ? (
      `${MB(m.got)} of ${MB(m.total)} MB`
    ) : m.state === 'ready' && setup ? (
      'On this Mac'
    ) : m.state === 'ready' ? (
      <>
        On this Mac ·{' '}
        <button type="button" onClick={() => model('remove')} className="hover:text-fg">
          Remove
        </button>
      </>
    ) : m.state === 'failed' ? (
      <>
        <span className="text-danger">{m.message}</span> ·{' '}
        <button type="button" onClick={() => model('download')} className="hover:text-fg">
          Retry
        </button>
      </>
    ) : setup ? (
      <span className="flex items-center gap-1">
        <Download size={12} />
        {MODEL_MB} MB · stays on this Mac
      </span>
    ) : (
      `${MODEL_MB} MB · this Mac`
    );
  const natural = voice !== 'system';
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        {setup ? (
          <button
            type="button"
            role="radio"
            aria-checked={natural}
            onClick={() => pick(natural ? voice : 'F1')}
            className="flex items-center gap-1.5 rounded-md px-2.5 font-medium outline-none focus-visible:ring-2 focus-visible:ring-accent"
          >
            <Radio on={natural} />
            Natural
          </button>
        ) : (
          <span className="font-medium text-muted">Natural</span>
        )}
        <span className="truncate text-xs text-muted">{note}</span>
      </div>
      {(['F', 'M'] as const).map((g) => (
        <div key={g} className="flex items-center gap-1.5">
          <span className="w-12 shrink-0 text-xs text-muted">{g === 'F' ? 'Female' : 'Male'}</span>
          {[1, 2, 3, 4, 5].map((i) => (
            <Chip key={i} preset={`${g}${i}` as Preset} n={n} voice={voice} pick={pick} plain={!!setup} />
          ))}
        </div>
      ))}
    </>
  );
}

function Chip({
  preset,
  n,
  voice,
  pick,
  plain,
}: {
  preset: Preset;
  n: Natural;
  voice: Natural['voice'];
  pick: (p: Preset) => void;
  plain: boolean;
}) {
  const m = n.model;
  const picked = voice === preset;
  const coming = m.state === 'downloading';
  const share = coming && m.total ? m.got / m.total : 0;
  const filled = picked && (m.state === 'ready' || plain);
  const absent = m.state === 'none' || m.state === 'failed';
  return (
    <button
      type="button"
      onClick={() => pick(preset)}
      disabled={coming}
      aria-pressed={picked}
      className={`relative flex h-7 min-w-0 flex-1 items-center justify-center gap-1 rounded-full px-1.5 text-xs outline-none focus-visible:ring-2 focus-visible:ring-accent ${filled ? 'border border-accent bg-selected text-accent' : picked && coming ? 'text-accent' : coming ? 'border border-border/50 text-muted/50' : 'border border-border text-fg hover:bg-hover'}`}
    >
      {picked && coming && !plain && (
        <svg className="pointer-events-none absolute inset-0 size-full overflow-visible" aria-hidden>
          <rect x="0.75" y="0.75" style={RING} rx="13" fill="none" strokeWidth="1.5" className="stroke-border" />
          <rect
            x="0.75"
            y="0.75"
            style={RING}
            rx="13"
            fill="none"
            strokeWidth="1.5"
            pathLength={1}
            strokeDasharray="1"
            strokeDashoffset={1 - share}
            className="stroke-accent"
          />
        </svg>
      )}
      {absent ? (
        !plain && <Download size={10} className="shrink-0 text-muted" />
      ) : coming && plain ? null : (
        <Play size={9} className="shrink-0 fill-current" />
      )}
      {NAMES[preset]}
    </button>
  );
}
