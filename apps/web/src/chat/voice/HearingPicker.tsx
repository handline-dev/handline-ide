// The Voice input popover on the mic: what hears a hold on this Mac (Apple's speech, or the best model once it is downloaded) and, while
// Apple is in use, the language it listens in. Choices apply at once and are kept for this Mac.
import { Popover as P } from '@base-ui/react/popover';
import { Check } from 'lucide-react';
import { useRef, type ReactNode, type RefObject } from 'react';
import { ModelRow } from '#src/chat/voice/ModelRow.tsx';
import { Segments } from '#src/chat/voice/Segments.tsx';
import { useHearing, type Hearing } from '#src/chat/voice/voice.ts';
import { shell } from '#src/shell.ts';
import { floatingSurface } from '#src/ui/Popover.tsx';

const MODEL_MB = 879;

/** `anchor`: the mic it points at. */
export function HearingPicker({
  anchor,
  open,
  onOpenChange,
}: {
  anchor: RefObject<HTMLElement | null>;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const h = useHearing();
  const popup = useRef<HTMLDivElement>(null);
  if (!h) return null;
  return (
    <P.Root open={open} onOpenChange={(o) => onOpenChange(o)}>
      <P.Portal>
        <P.Positioner anchor={anchor} side="top" align="start" sideOffset={4} collisionPadding={8} className="z-50">
          <P.Popup ref={popup} initialFocus={popup} className={`${floatingSurface} p-3 text-sm`}>
            <Body h={h} />
          </P.Popup>
        </P.Positioner>
      </P.Portal>
    </P.Root>
  );
}

function Body({ h }: { h: Hearing }) {
  const v = shell()?.voice;
  if (!v) return null;
  // Best picked but not on this Mac yet: Apple hears until it is.
  const best = h.available && h.engine === 'best' && h.model.state === 'ready';
  const absent = h.model.state === 'none' || h.model.state === 'failed';
  const pickBest = () => {
    void v.setHearing('best');
    if (absent) void v.hearingModel('download');
  };
  return (
    <div className="flex w-88 flex-col gap-2.5">
      <span className="font-medium text-muted">Voice input</span>
      <button
        type="button"
        onClick={() => void v.setHearing('apple')}
        className={`flex h-8 items-center gap-1.5 rounded-md border px-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent ${best ? 'border-border text-fg' : 'border-accent text-accent'}`}
      >
        <Engine on={!best} name="Apple" by="System" />
      </button>
      {h.available && (
        <ModelRow on={best} model={h.model} mb={MODEL_MB} pick={pickBest} act={(what) => void v.hearingModel(what)}>
          <Engine on={best} name="Best" by="Qwen3-ASR" />
        </ModelRow>
      )}
      {!best && (
        <>
          <span className="font-medium text-muted">Language</span>
          <Segments
            items={[{ value: null, label: 'Auto' }, ...h.languages.map((l) => ({ value: l, label: nameOf(l) }))]}
            value={h.language}
            pick={(l) => void v.setHearingLanguage(l)}
          />
        </>
      )}
    </div>
  );
}

/** The check keeps its place when off, so both names line up. */
function Engine({ on, name, by }: { on: boolean; name: string; by: string }): ReactNode {
  return (
    <>
      <Check size={14} className={`shrink-0 ${on ? '' : 'invisible'}`} />
      {name}
      <span className="text-xs text-muted">{by}</span>
    </>
  );
}

/** A language in its own words: ko-KR is 한국어. */
const nameOf = (tag: string) => {
  const language = tag.split(/[-_]/)[0];
  return new Intl.DisplayNames([language], { type: 'language' }).of(language) ?? tag;
};
