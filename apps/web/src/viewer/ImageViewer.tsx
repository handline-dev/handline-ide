// The web's one picture viewer: full screen, zoom and pan (Stage.tsx), arrows step pictures. With `onMarked`, a pen drag makes a
// numbered mark with a comment; Done hands each picture back with its marks (chat/marked.tsx draws them in), Cmd+Enter also sends.
import {
  initialMarks,
  keptMarks,
  letterOf,
  marksReducer,
  seedMarks,
  type Mark,
  type MarksAction,
  type MarksState,
  count,
} from '@handline/app-core/shared';
import { useAttachmentUrl, usePreloadOriginal } from '@handline/app-data';
import { ChevronLeft, ChevronRight, Copy, Download, PenLine, SendHorizontal, Undo2, X } from 'lucide-react';
import { SendTarget } from '#src/viewer/SendTarget.tsx';
import { Button } from '#src/ui/Button.tsx';
import { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { copy } from '#src/ui/copy.ts';
import { toast } from '#src/ui/toast.tsx';
import { useLayer } from '#src/ui/layers.tsx';
import { bake } from '#src/viewer/bake.ts';
import { Stage, type StageControls } from '#src/viewer/Stage.tsx';
import { Tool, ZoomTools } from '#src/viewer/ZoomTools.tsx';

/** A picture to show: a daemon attachment by `id`, or any `url` (a blob, a capture). */
export type Picture = { id?: string; url?: string; name: string };

/** A picture as marked: which of the viewer's pictures (`index`), its marks with words, and the picture itself as a PNG. A caller
 * may add a `note`: text that goes into the message with the picture, after its marks' lines. */
export type MarkedPicture = { picture: Picture; index: number; marks: Mark[]; source: Blob; note?: string };

export function ImageViewer({
  pictures,
  start = 0,
  onClose,
  onMarked,
  doneLabel = 'Add to message',
  sendBare = false,
  sendTo,
  seed,
  from = 0,
  pen: penAtOpen = false,
}: {
  pictures: Picture[];
  start?: number;
  onClose: () => void;
  /** Takes the marked pictures on Done (Cmd+Enter too); without it the viewer only shows. */
  onMarked?: (marked: MarkedPicture[], to?: string) => void;
  doneLabel?: string;
  /** The done button shows with no mark too, and hands the pictures over as they are (a screenshot sent to the chat). */
  sendBare?: boolean;
  /** The agent a sent picture goes to: the button names it and a chevron picks another, whom `onMarked` gets as `to`. */
  sendTo?: string;
  /** Marks a picture already carries, to change: a seeded picture comes back on Done even with none left. */
  seed?: (Mark[] | undefined)[];
  /** Marks before these pictures in the message: the numbers continue from them. */
  from?: number;
  /** The pen is on as the viewer opens (a picture about to be sent). */
  pen?: boolean;
}) {
  const [at, setAt] = useState(Math.min(start, pictures.length - 1));
  const pic = pictures[at];
  const full = useAttachmentUrl(pic.id ?? '', { thumb: false });
  const url = pic.url ?? full.url;
  const preload = usePreloadOriginal();
  useEffect(() => {
    for (const near of [pictures[at - 1], pictures[at + 1]]) if (near?.id && !near.url) preload(near.id);
  }, [pictures, at, preload]);
  const canMark = !!onMarked;
  const [pen, setMarking] = useState(penAtOpen && canMark);
  // The pen waits for the picture: stepping to one still loading lays it down until it is here.
  const marking = pen && !!url;
  const [states, setStates] = useState<Record<number, MarksState>>({});
  const stateOf = (all: Record<number, MarksState>, i: number) => all[i] ?? (seed?.[i] ? seedMarks(seed[i]) : initialMarks());
  const marks = stateOf(states, at);
  const dispatch = useCallback(
    (a: MarksAction) => setStates((all) => ({ ...all, [at]: marksReducer(stateOf(all, at), a) })),
    // stateOf reads only the seed, fixed while the viewer is open
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [at],
  );
  const [zoom, setZoom] = useState(1);
  const image = useRef<HTMLImageElement>(null);
  const images = useRef<Record<number, HTMLImageElement>>({});
  const controls = useRef<StageControls>(null);
  const root = useRef<HTMLDivElement>(null);
  const keptAt = (i: number) => keptMarks(stateOf(states, i).marks).length;
  // Numbers run on across the pictures: this one's start after the kept marks of those before it.
  const fromOf = (i: number) => from + pictures.slice(0, i).reduce((n, _, j) => n + keptAt(j), 0);
  const kept = pictures.reduce((n, _, i) => n + keptAt(i), 0);
  // Each picture's marks with words against those it came with: a note opened and left empty changes nothing.
  const changed = pictures.some((_, i) => {
    const now = keptMarks(stateOf(states, i).marks);
    return JSON.stringify(now) !== JSON.stringify(keptMarks(seed?.[i] ?? []));
  });
  const [ready, setReady] = useState<Record<number, boolean>>({});
  // A picture goes as it is once it is here, and not over a mark still waiting for its words.
  const canFinish = changed || (sendBare && !!ready[at] && marks.marks.every((m) => m.text.trim()));
  const finishing = useRef(false);
  const [picked, setPicked] = useState<string | null>(null);

  useEffect(() => {
    if (image.current) images.current[at] = image.current;
  });

  const handOver = async () => {
    const out: MarkedPicture[] = [];
    for (const [i, p] of pictures.entries()) {
      const m = keptMarks(stateOf(states, i).marks);
      const img = images.current[i];
      // A seeded picture not opened is unchanged; one opened comes back even with its marks all gone.
      if (!(m.length || (seed?.[i] && states[i])) || !img) continue;
      const source = await bake(img, [], 0);
      if (source) out.push({ picture: p, index: i, marks: m, source });
    }
    // Nothing marked: each picture as it is, for a caller that takes them so (sendBare).
    if (!out.length && sendBare)
      for (const [i, p] of pictures.entries()) {
        const img = images.current[i];
        const source = img && (await bake(img, [], 0));
        if (source) out.push({ picture: p, index: i, marks: [], source });
      }
    onMarked?.(out, sendTo && (picked ?? sendTo));
    onClose();
  };
  const done = async () => {
    if (!canFinish || finishing.current) return;
    finishing.current = true;
    await handOver().finally(() => (finishing.current = false));
  };

  const step = (by: number) => setAt((a) => Math.min(pictures.length - 1, Math.max(0, a + by)));
  const live = useRef({ step, dispatch, canMark, url, done });
  useEffect(() => void (live.current = { step, dispatch, canMark, url, done }));
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    root.current?.focus();
    const key = (e: KeyboardEvent) => {
      const { step, dispatch, canMark, url, done } = live.current;
      // Cmd+Enter, in a note too, is Done: the marks go into the message, which is not sent.
      const finish = (e.metaKey || e.ctrlKey) && e.key === 'Enter';
      if (finish && canMark && !e.isComposing) {
        e.preventDefault();
        if (!e.repeat) void done();
        return;
      }
      if (e.target instanceof Element && e.target.closest('input, textarea')) return;
      // Letters by the key pressed (letterOf): with a Korean input on, M types another letter.
      const plainM = letterOf(e) === 'm' && !e.metaKey && !e.ctrlKey;
      if ((e.metaKey || e.ctrlKey) && letterOf(e) === 'z') {
        e.preventDefault();
        dispatch({ type: 'undo' });
      } else if (e.key === 'ArrowLeft') step(-1);
      else if (e.key === 'ArrowRight') step(1);
      else if (plainM && canMark && url) setMarking((v) => !v);
      else if (!url) return;
      else if (e.key === '0') controls.current?.fit();
      else if (e.key === '=' || e.key === '+') controls.current?.zoomBy(1.25);
      else if (e.key === '-') controls.current?.zoomBy(0.8);
    };
    addEventListener('keydown', key);
    return () => {
      removeEventListener('keydown', key);
      // The message box a marked picture went to may have taken the cursor by now.
      if (document.activeElement === document.body) before?.focus?.();
    };
  }, []);

  const copyPicture = async () => {
    if (!url) return;
    const blob = await fetch(url).then(
      (r) => r.blob(),
      () => null,
    );
    if (blob) void copy(blob, 'the picture', { say: true });
    else toast("Couldn't copy the picture", { tone: 'warning' });
  };

  // Two entries: the open note over the viewer, so Esc closes the note first and the viewer next.
  useLayer({ close: onClose, cover: 'still', root });
  useLayer({ close: () => dispatch({ type: 'open', id: null }), on: marks.open !== null, root });
  return createPortal(
    <div
      ref={root}
      role="dialog"
      aria-modal="true"
      aria-label={pic.name}
      tabIndex={-1}
      className="fixed inset-0 z-50 flex flex-col dark bg-bg text-fg outline-none"
    >
      <div className="flex h-12 flex-none items-center gap-1 px-3 text-sm" style={{ paddingLeft: 'calc(12px + var(--lights-w, 0px))' }}>
        <span className="min-w-0 truncate px-2 text-muted">{pic.name}</span>
        {pictures.length > 1 && <span className="text-muted tabular-nums">{`${at + 1} / ${pictures.length}`}</span>}
        <span className="flex-1" />
        {/* The tools stay in their places while the picture loads, dimmed until it is here. */}
        <ZoomTools zoom={zoom} disabled={!url} controls={controls} />
        <span className="mx-1 h-5 w-px bg-border" />
        {canMark && (
          <>
            <Tool label="Mark (M)" on={marking} disabled={!url} onClick={() => setMarking((v) => !v)}>
              <PenLine size={16} />
            </Tool>
            <Tool label="Undo (⌘Z)" disabled={!marks.past.length} onClick={() => dispatch({ type: 'undo' })}>
              <Undo2 size={16} />
            </Tool>
          </>
        )}
        <Tool label="Copy" disabled={!url} onClick={() => void copyPicture()}>
          <Copy size={15} />
        </Tool>
        {url ? (
          <a
            href={url}
            download={pic.name}
            title="Save"
            aria-label="Save"
            className="grid size-8 place-items-center rounded-md text-muted outline-none hover:bg-hover hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
          >
            <Download size={15} />
          </a>
        ) : (
          <Tool label="Save" disabled>
            <Download size={15} />
          </Tool>
        )}
        <span className="mx-1 h-5 w-px bg-border" />
        <Tool label="Close (Esc)" onClick={onClose}>
          <X size={18} />
        </Tool>
      </div>
      <div className="relative flex min-h-0 flex-1">
        {url ? (
          <Stage
            key={at}
            url={url}
            name={pic.name}
            marking={marking}
            marks={marks}
            from={fromOf(at)}
            dispatch={dispatch}
            image={image}
            onZoom={setZoom}
            onReady={() => setReady((all) => ({ ...all, [at]: true }))}
            controls={controls}
            onScrim={onClose}
          />
        ) : (
          <p className="m-auto text-sm text-muted">
            {full.failed ? 'Did not load' : full.removed ? 'Deleted' : full.gone ? 'No longer kept' : 'Loading…'}
          </p>
        )}
        {at > 0 && <Side side="left" onClick={() => step(-1)} />}
        {at < pictures.length - 1 && <Side side="right" onClick={() => step(1)} />}
      </div>
      <div className="flex h-14 flex-none items-center justify-center px-4 text-sm text-muted">
        {canMark && (marks.marks.length > 0 || kept > 0 || sendBare || changed) && (
          // The count hangs off the button's left, out of the row, so the button stays centred as it comes and grows.
          <span className="relative flex">
            {kept > 0 && (
              <span className="absolute inset-y-0 right-full mr-3 flex items-center whitespace-nowrap tabular-nums">
                {count(kept, 'comment')}
              </span>
            )}
            {sendTo ? (
              <SendTarget agent={sendTo} target={picked ?? sendTo} onTarget={setPicked} disabled={!canFinish} onSend={() => void done()} />
            ) : (
              <Button
                variant="primary"
                icon={<SendHorizontal />}
                title={`${doneLabel} (⌘Enter)`}
                disabled={!canFinish}
                onClick={() => void done()}
                className="h-8"
              >
                {doneLabel}
              </Button>
            )}
          </span>
        )}
      </div>
    </div>,
    document.body,
  );
}

function Side({ side, onClick }: { side: 'left' | 'right'; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-label={side === 'left' ? 'Previous image' : 'Next image'}
      onClick={onClick}
      className={`absolute top-1/2 ${side === 'left' ? 'left-3' : 'right-3'} grid size-10 -translate-y-1/2 place-items-center rounded-full bg-surface text-fg outline-none hover:bg-hover focus-visible:ring-2 focus-visible:ring-accent`}
    >
      {side === 'left' ? <ChevronLeft size={20} /> : <ChevronRight size={20} />}
    </button>
  );
}
