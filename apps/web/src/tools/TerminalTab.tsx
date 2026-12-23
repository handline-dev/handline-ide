import { MessageCircle, Play } from 'lucide-react';
import { putShellEnd, putShellGone, type ShellEnd } from '#src/terminal/shellEnd.ts';
import { RunFoot } from '#src/terminal/RunFoot.tsx';
// An agent's terminal on the `bytes` channel: xterm.js draws the host's own escape codes, colour and cursor included.
import { useContext, useEffect, useRef, useState } from 'react';
import { PaneFocused } from '#src/layout/openTab.tsx';
import { isWindowGone, paneKey, type AgentDetail, type ByteListener, type ByteTerminalView, type ByteViewState } from '@handline/client';
import { useStore } from '@handline/app-react';
import { useAgents, useAgentDetail, useNameOf, useWrite } from '@handline/app-data';
import { activityOf } from '@handline/app-core/shared';
import { AgentHold } from '#src/ui/AgentHold.tsx';
import { keep, reclaim } from '#src/terminal/keep.ts';
import {
  DEFAULT_FONT,
  MAX_UNWRITTEN,
  cursorShift,
  fontFor,
  gridToSend,
  AGENT_MIN,
  guard,
  isEscapeChord,
  keySender,
  markerLabel,
  paint,
  type PaneTerm,
} from '#src/terminal/core.ts';
import { traceResize } from '#src/terminal/trace.ts';
import { useTerminalDrop } from '#src/terminal/TerminalDrop.tsx';
import { Button } from '#src/ui/Button.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { TYPED } from '#src/ui/windows.ts';

/** How long a terminal waits after its last resize before it tells the daemon its new size. */
const RESIZE_MS = 150;
const SKELETON_DELAY_MS = 150;
const SKELETON_MIN_MS = 300;
const SKELETON_ROWS = [64, 82, 48, 90, 36, 72, 56, 28]; // percent of the width, in the shape of a screen of text
const utf8 = new TextEncoder();
const NOTE: Record<ByteViewState, string> = { attaching: '', live: '', stale: 'Reconnecting…', failed: '' };

/** The skeleton of the first load: shown after a short delay, then kept for a minimum so it does not flash. */
function useSkeleton(loading: boolean): boolean {
  const [shown, setShown] = useState(false);
  useEffect(() => {
    if (loading) {
      const t = setTimeout(() => setShown(true), SKELETON_DELAY_MS);
      return () => clearTimeout(t);
    }
    if (!shown) return;
    const t = setTimeout(() => setShown(false), SKELETON_MIN_MS);
    return () => clearTimeout(t);
  }, [loading, shown]);
  return shown;
}

const reasonOf = (e: unknown) => (e as { reason?: string }).reason ?? (e as Error).message;

export function TerminalTab({ agent }: { agent: string }) {
  const q = useAgentDetail(agent);
  const word = useNameOf()(agent);
  if (!q.data)
    return (
      <div className="grid min-h-0 flex-1 place-items-center bg-term-bg text-xs text-term-ink">
        {q.isError && <LoadFailed what={word} error={q.error} busy={q.isFetching} retry={q.refetch} layout="page" />}
      </div>
    );
  return <BytesTab agent={agent} detail={q.data} />;
}

/** A plain shell in the agent's worktree, by the handle shell.open gave when its tab was opened. */
export function ShellTab({ agent, handle }: { agent: string; handle: string }) {
  return <BytesTab agent={agent} shell={handle} detail={{ terminal: handle }} />;
}

/** A shell tab: an agent's names it (its worktree), a plain one names no agent and is drawn as nobody's, titled Terminal. */
export function AnyShellTab({ agent, handle }: { agent: string | null | undefined; handle: string }) {
  return agent ? <ShellTab agent={agent} handle={handle} /> : <PaneTab handle={handle} label="Terminal" />;
}

/** A window that belongs to no agent (a tool's install), by the handle the daemon gave for it. */
export function PaneTab({ handle, label }: { handle: string; label: string }) {
  return <BytesTab agent="" label={label} shell={handle} detail={{ terminal: handle }} />;
}

/** A window shown small inside a card: it fits its font to the host's grid, never resizes it, and takes no focus on its own. */
export function InlinePane({
  handle,
  takesKeys = false,
}: {
  handle: string;
  /** It takes the keys as it goes live. */ takesKeys?: boolean;
}) {
  return (
    <PaneFocused.Provider value={takesKeys}>
      <BytesTab agent="" label="Terminal" shell={handle} detail={{ terminal: handle }} follows />
    </PaneFocused.Provider>
  );
}

// A follower taller than its box shows the host's newest rows, as a terminal scrolled to the bottom does.
const BOTTOM = 'flex flex-col justify-end [&>div]:shrink-0';

/** A terminal's rows before they come. */
const Rows = () => (
  <div className="term-skeleton absolute inset-0 flex flex-col gap-2 bg-term-bg px-2.5 py-3" aria-hidden="true">
    {SKELETON_ROWS.map((w, i) => (
      <div
        key={i}
        className="term-skeleton-row h-3 animate-pulse rounded-sm bg-term-ink/20 motion-reduce:animate-none"
        style={{ width: `${w}%` }}
      />
    ))}
  </div>
);

/** `shell`: a shell's handle instead of the agent's own terminal. It has no input holder, so typing needs no take. */
function BytesTab({
  agent,
  label,
  shell,
  detail,
  follows = false,
}: {
  agent: string;
  label?: string;
  shell?: string;
  follows?: boolean; // follows the host's size and never sets it
  detail: Pick<AgentDetail, 'terminal'>;
}) {
  const nameOf = useNameOf();
  const word = label ?? nameOf(agent);
  const store = useStore();
  const host = useRef<HTMLDivElement>(null);
  const takeInput = useWrite('input.take', agent);
  const releaseInput = useWrite('input.release', agent);
  const { mutate: take } = takeInput;
  const { mutate: release } = releaseInput;
  const live = useRef<{ view: ByteTerminalView; pane: PaneTerm } | null>(null);
  const [state, setState] = useState<ByteViewState>('attaching');
  const [failure, setFailure] = useState('');
  const [title, setTitle] = useState('');
  const [everLive, setEverLive] = useState(false);
  const [holds, setHolds] = useState(false); // this device holds the input: keys go in and the pane sets the size
  const [refused, setRefused] = useState('');
  const [heldBy, setHeldBy] = useState(''); // someone else holds the input: a click cannot take it
  const [attempt, setAttempt] = useState(0); // Retry runs the effect again
  const [end, setEnd] = useState<ShellEnd | null>(null);
  const hasTerminal = !!detail.terminal;
  const listed = useAgents().data?.agents.find((a) => a.key === agent);
  const working = !!listed && activityOf(listed) === 'working';
  const key = shell ? paneKey(shell) : agent; // what the view and the kept screen are filed under
  // Read when the shell goes live: one behind the town or in a pane beside takes no keys.
  const keys = useRef(true);
  const focused = useContext(PaneFocused);
  useEffect(() => {
    keys.current = focused;
  });

  useEffect(() => {
    if (!hasTerminal) return;
    let cancelled = false,
      cleanup = () => {};
    void (async () => {
      const make = (await import('#src/terminal/xterm.ts')).createXterm;
      if (cancelled) return;
      const el = host.current!;
      const back = reclaim(key); // a quick switch back shows the last screen at once; the new snapshot repaints it
      const stage = back?.stage ?? el.appendChild(document.createElement('div'));
      if (back) el.appendChild(stage);
      const title = back?.title ?? { to: setTitle };
      title.to = setTitle;
      const pane = back?.pane ?? make(stage);
      const quiet = back?.quiet ?? guard(pane.term, (t) => title.to(t));
      let unwritten = 0;
      let wasLive = false;
      let holding = false,
        asked = false, // a take is on its way
        otherHolds = false, // another person holds the input: they size the terminal and this pane only scales its font
        timer: ReturnType<typeof setTimeout> | undefined;
      /** The pane sizes the host unless another person holds the input: the one who holds, or anyone while nobody does. */
      const sizes = () => !follows && (holding || !otherHolds);
      const sendSize = () => {
        const v = live.current?.view;
        const g = v && v.state === 'live' && sizes() ? gridToSend(pane.propose(), v, shell ? undefined : AGENT_MIN) : null;
        if (v && g) {
          traceResize('ask', `${g.cols}x${g.rows} (host ${v.cols}x${v.rows})`);
          void store.client.bytes.resize(v, g.cols, g.rows).catch(() => {}); // a refused size leaves the grid as it is
        }
      };
      /** The window changed (or the pane just went live): ask the host for the grid that fits it, after a short debounce. */
      const layout = () => {
        const v = live.current?.view;
        if (!v) return;
        traceResize('observer', `${el.clientWidth}x${el.clientHeight}`);
        if (!sizes()) return pane.setFontSize(fontFor(el.clientWidth, v.cols));
        clearTimeout(timer);
        timer = setTimeout(sendSize, RESIZE_MS);
        repaint();
      };
      /** The host's grid changed, whoever changed it. Never asks for a size: two panes of different sizes would trade sizes for ever. */
      const repaint = () => {
        const v = live.current?.view;
        if (!v) return;
        // Following the host's grid would move what this pane proposes; an agent's pane shrinks its font to fit 80 cols.
        const px = !sizes() ? fontFor(el.clientWidth, v.cols) : shell ? DEFAULT_FONT : fontFor(el.clientWidth, AGENT_MIN.cols);
        traceResize('host', `${v.cols}x${v.rows}, font ${px}, sizes ${sizes()} holders ${v.holders.map((h) => h.kind).join()}`);
        pane.setFontSize(px);
      };
      const watch = new ResizeObserver(layout);
      const sendKeys = keySender(
        (data) => (live.current ? store.client.bytes.input(live.current.view, data) : Promise.resolve()), // keys queued past a detach are dropped
        (e) => setRefused(e.message),
      );
      const typing = pane.term.onData((d) => {
        if (holding && live.current) sendKeys(utf8.encode(d));
      });
      const grab = () => {
        const v = live.current?.view;
        const taken = holding || v?.holders.some((h) => h.kind !== 'daemon');
        if (shell || v?.state !== 'live' || taken) return;
        asked = true;
        take({ agent }, { onError: () => (asked = false) }); // a refusal is reported by the write
      };
      /** The one key the app keeps: the terminal lets go of the keyboard and the hold is released. */
      const leave = (e: KeyboardEvent) => {
        if (!isEscapeChord(e)) return;
        pane.blur?.();
        if (holding && !shell) release({ agent });
      };
      /** Focus leaving the terminal (a click elsewhere) lets go of the hold, one still on its way too: the writes go in order. */
      const drop = (e: FocusEvent) => {
        if (shell || stage.contains(e.relatedTarget as Node | null)) return;
        if (holding || asked) release({ agent });
        asked = false;
      };
      stage.addEventListener('mousedown', grab);
      stage.addEventListener('focusout', drop);
      stage.addEventListener('focusin', grab);
      stage.addEventListener('keydown', leave);
      watch.observe(el);
      const fitted = pane.onFit?.(layout); // xterm measures its cells after it first draws: no element resize says so
      const box = () => el.clientHeight - parseFloat(getComputedStyle(el).paddingTop) - parseFloat(getComputedStyle(el).paddingBottom);
      const cursor = follows
        ? pane.onCursor?.((row, rows) => {
            const shift = cursorShift({ row, rows, screen: stage.offsetHeight, box: box() });
            stage.style.transform = shift ? `translateY(${shift}px)` : '';
          })
        : undefined;
      let off = () => {};
      /** The daemon names a holder by the caller's name (a device's own name), not the person's key. */
      const mine = (h: ByteTerminalView['holders'][number]) => h.name === store.callerName;
      /** The view's state, holders included: what the person sees, and whether this pane sizes the host (on going live and on any change). */
      const settle = (v: ByteTerminalView) => {
        setState(v.state);
        // A view that never attached knows no run: it must not wipe the one last heard.
        if (shell && !follows && v.terminal) {
          putShellEnd(shell, { run: v.run, closed: v.closed });
          setEnd({ run: v.run, closed: v.closed });
        } else if (shell && !follows && v.closed) setEnd(putShellGone(shell));
        setFailure(v.failure);
        const now = v.state === 'live' && (!!shell || v.holders.some((h) => h.kind !== 'daemon' && mine(h)));
        const other = v.state === 'live' && v.holders.some((h) => h.kind !== 'daemon' && !mine(h));
        setHeldBy(v.holders.find((h) => h.kind !== 'daemon' && !mine(h))?.name ?? '');
        const wentLive = v.state === 'live' && !wasLive;
        wasLive = v.state === 'live';
        if (now !== holding || other !== otherHolds || wentLive) {
          if (now !== holding) setRefused('');
          holding = now;
          asked = false;
          otherHolds = other;
          setHolds(now);
          layout();
        }
        if (v.state === 'live') setEverLive(true);
        // A shell is opened to be typed in (a command run from the chat may ask for input at once): it takes the keys as it goes live.
        if (wentLive && shell && keys.current) pane.focus();
      };
      const onEvent: ByteListener = (e, v) => {
        if (e.type === 'marker') return pane.mark(markerLabel(e.marker));
        if (e.type === 'state') return void settle(v);
        if (e.type === 'write') unwritten += e.data.length;
        paint({ term: pane.term, view: v, e, done: (n) => (unwritten -= n) });
        if (e.type === 'reset') repaint();
        if (unwritten > MAX_UNWRITTEN) {
          unwritten = 0;
          void store.client.bytes.resync(v); // a stream the screen cannot keep up with is dropped and taken again
        }
      };
      try {
        const opened = shell ? await store.client.bytes.openPane(shell, onEvent) : await store.client.bytes.open(agent, onEvent);
        off = opened.off;
        live.current = { view: opened.view, pane };
        settle(opened.view);
        layout(); // a state notice that came while opening found no view yet
      } catch (e) {
        setState('failed');
        if (shell && !follows) setEnd(isWindowGone(e) ? putShellGone(shell) : null);
        setFailure(reasonOf(e));
      }
      cleanup = () => {
        watch.disconnect();
        fitted?.dispose();
        cursor?.dispose();
        stage.style.transform = '';
        clearTimeout(timer);
        typing.dispose();
        stage.removeEventListener('mousedown', grab);
        stage.removeEventListener('focusin', grab);
        stage.removeEventListener('focusout', drop);
        stage.removeEventListener('keydown', leave);
        off();
        if (live.current) {
          void store.client.bytes.close(key).catch(() => {}); // the daemon closes an unread stream itself
        }
        live.current = null;
        keep(key, { stage, pane, quiet, title });
      };
      if (cancelled) cleanup();
    })();
    return () => {
      cancelled = true;
      cleanup();
    };
  }, [store, agent, shell, key, hasTerminal, attempt, take, release, follows]);

  const dropHandlers = useTerminalDrop(shell, (text) => {
    const v = live.current?.view;
    if (v) store.client.bytes.input(v, utf8.encode(text)).catch((e: unknown) => setRefused(reasonOf(e)));
  });
  const skeleton = useSkeleton(hasTerminal && state === 'attaching' && !everLive);
  const failed = state === 'failed' && !end?.closed; // a window that is gone has its footer: no reason, nothing to retry
  const note = hasTerminal && failed ? failure : hasTerminal ? NOTE[state] : '';

  return (
    <div className="terminal-tab flex min-h-0 min-w-0 flex-1 flex-col">
      <div
        className={`terminal xterm-pane relative flex min-h-0 min-w-0 flex-1 flex-col bg-term-bg${state === 'stale' || !hasTerminal ? ' dim [&_.xterm-host]:opacity-55' : ''}`}
        title={title}
        {...dropHandlers}
      >
        <div
          className={`xterm-host min-h-0 min-w-0 flex-1 overflow-hidden px-2.5 py-2 ${follows ? BOTTOM : '[&>div]:h-full'}`}
          ref={host}
          {...(!follows && { [TYPED]: '' })}
          aria-label={`Terminal of ${word}`}
        />
        {!hasTerminal && (listed?.chat_only ? <ChatOnly /> : <StartTerminal agent={agent} />)}
        {state === 'live' && (heldBy && !holds ? true : !shell && !!listed?.session_mode_now) && (
          <AgentHold
            agent={agent}
            holder={heldBy && !holds ? { kind: 'person', name: heldBy } : holds ? { kind: 'you' } : { kind: 'agent' }}
            act="typing"
            idle={working ? null : {}}
            onTake={() => take({ agent, force: true })}
            // Pressing it moves the focus out of the terminal, which releases the input (drop above).
            onGiveBack={() => {}}
          />
        )}
        {skeleton && <Rows />}
        <div className="grid-status px-2.5 pb-1.5 text-xs text-warning-text empty:hidden">
          {note}
          {refused || (takeInput.error ? `Could not take the input: ${reasonOf(takeInput.error)}` : '')}
          {failed && (
            <Button className="ml-2" onClick={() => setAttempt((n) => n + 1)}>
              Retry
            </Button>
          )}
        </div>
      </div>
      {shell && end && <RunFoot handle={shell} agent={agent} end={end} />}
    </div>
  );
}

/** A chat-only agent has no terminal to start: one muted line where the button would be. */
function ChatOnly() {
  return (
    <div className="absolute inset-0 z-10 flex items-center justify-center gap-1.5 text-xs text-term-ink">
      <MessageCircle size={14} />
      Chat only
    </div>
  );
}

/** While no terminal runs: one button that starts it. The pane attaches by itself once the daemon records the terminal. */
function StartTerminal({ agent }: { agent: string }) {
  const start = useWrite('session.start', agent);
  return (
    <div className="absolute inset-0 z-10 flex flex-col items-center justify-center gap-2">
      <Button variant="primary" icon={<Play />} busy={start.isPending} onClick={() => start.mutate({ agent })}>
        Start terminal
      </Button>
      {start.error ? <span className="text-xs text-term-ink">Could not start it: try again</span> : null}
    </div>
  );
}
