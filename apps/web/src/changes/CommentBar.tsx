// The bar at the foot of a diff: how many comments are pending, a way to step through them, one Send for all; after a send, whether the agent is at it and how
// many sent ones changed the code. On a task they go as a comment (a done one reopens); a worktree has no task, so they go to its chat.
// A task comment that did not go keeps its drafts.
import { sendAllLabel, lineCommentsSummary, lineCommentsText, taskCommentRoute, type LineComment } from '@handline/app-core/tasks';
import type { SentPlace } from '#src/changes/sentComments.ts';
import { useChat, useChatActions, useNameOf, usePending, useRead, useWrite } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { ChevronDown, ChevronUp, SendHorizontal } from 'lucide-react';
import { createContext, useContext, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import type { Commenting, Sender } from '#src/changes/DiffRows.tsx';
import { REVEAL } from '#src/changes/DiffView.tsx';
import { agentPlace, taskPlace, useLineDrafts } from '#src/changes/lineDrafts.ts';
import { sendAll } from '#src/changes/openBoxes.ts';
import { LeaveTab } from '#src/layout/openTab.tsx';
import { toBottom } from '#src/tools/TaskTurn.ts';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** Where a pane that scrolls its diff keeps the bar: under the scroller, so the bar is never covered and never moves the code. */
export const BarSlot = createContext<HTMLElement | null>(null);

const failed = (what: string) => (e: unknown) => toastFailed(what, e, { ms: 8000 });

/** Sends a task's comments: the whole text as one comment, which its agent is told in one cut line and reads whole with `hl task
 *  show`; a done task is then opened again, its reason the text's first line. */
export function useTaskSender(task: number): Sender | null {
  const t = useRead('task.get', { task }).data;
  const me = useMe();
  const drafts = useLineDrafts(taskPlace(task));
  const add = useWrite('task.comment.add', String(task), { sayRefused: failed('The comments did not go') });
  const reopen = useWrite('task.reopen', undefined, { sayRefused: failed("Sent · couldn't reopen") });
  const busy = usePending('task.comment.add').some((p) => p.task === task);
  const name = useNameOf();
  const leave = useContext(LeaveTab);
  if (!t) return null;
  const route = taskCommentRoute(t, me, { n: Math.max(1, drafts.list.length), nameOf: name });
  const readWith = `hl task show T${task}`;
  const send = async (sent: LineComment[]) => {
    toBottom(task);
    try {
      await add.mutateAsync({ task, text: lineCommentsText(sent, { readWith }) });
    } catch {
      return; // said by the write
    }
    drafts.markSent(sent);
    leave?.();
    if (route.via === 'reopen')
      await reopen.mutateAsync({ task, note: lineCommentsSummary(sent, readWith) }).catch(() => {
        // said by the write
      });
  };
  const who = route.reader;
  return {
    label: route.label,
    busy,
    send: (cs) => void send(cs),
    who: name(who ?? t.to),
    working: t.state === 'doing' && !!who && who === (t.acting ?? t.to),
  };
}

/** Sends a worktree's comments as one message in the agent's chat, as the chat's own box sends one. From then on the chat's row is
 *  the message: one that does not go stays there with Retry (the same send again, never a second one) and Discard. */
export function useChatSender(agent: string): Sender {
  const drafts = useLineDrafts(agentPlace(agent));
  const chat = useChatActions(agent);
  const working = useChat(agent).working.turn_running;
  const name = useNameOf()(agent);
  const leave = useContext(LeaveTab);
  const send = (sent: LineComment[]) => {
    chat.send(lineCommentsText(sent));
    drafts.markSent(sent);
    leave?.();
  };
  return { label: sendAllLabel(drafts.list.length, name), busy: false, send, who: name, working };
}

/** In the pane's slot when it has one; else at the foot of what scrolls, held there while the diff scrolls under it. */
function Docked({ children }: { children: ReactNode }) {
  const slot = useContext(BarSlot);
  if (slot) return createPortal(children, slot);
  return <div className="sticky bottom-0 z-20 -mx-4 -mb-4">{children}</div>;
}

/** The ones it steps through, as they read down the diff: file by file in the view's order, then by line. */
const inOrder = (cs: LineComment[], paths: string[]) =>
  [...cs].sort((x, y) => paths.indexOf(x.path) - paths.indexOf(y.path) || (x.lines?.from ?? 0) - (y.lines?.from ?? 0));

function useStepper(all: LineComment[], paths: string[]) {
  const bar = useRef<HTMLDivElement>(null);
  // The comment stepped to by its id, so a draft added or sent in between does not move the place.
  const [atId, setAtId] = useState('');
  const order = inOrder(all, paths);
  const go = (by: number) => {
    if (!order.length) return;
    const at = order.findIndex((c) => c.id === atId);
    let from = at;
    if (at < 0) from = by > 0 ? -1 : 0;
    const i = (from + by + order.length) % order.length;
    setAtId(order[i].id);
    const c = order[i];
    const pane = bar.current?.closest('[data-diff-pane]');
    pane?.querySelector('[data-diff-view]')?.dispatchEvent(new CustomEvent(REVEAL, { detail: c.path }));
    const find = (tries: number) => {
      const el = pane?.querySelector(`[data-draft="${c.id}"]`);
      if (el) el.scrollIntoView({ block: 'center' });
      else if (tries) requestAnimationFrame(() => find(tries - 1));
    };
    requestAnimationFrame(() => find(10));
  };
  return { bar, go };
}

/** The bar for the place `commenting` writes on. `placed`: what became of each sent comment of the diff shown. */
export function CommentBar({ commenting, paths, placed }: { commenting: Commenting; paths: string[]; placed: Map<string, SentPlace> }) {
  const { drafts, send, boxes, view } = commenting;
  const all = drafts.list.length ? drafts.list : drafts.sent;
  const { bar, go } = useStepper(all, paths);
  if (!all.length || !send) return null;
  const n = drafts.list.length;
  const told = drafts.sent.map((c) => placed.get(c.id)?.outcome ?? 'sent');
  const changed = told.filter((o) => o === 'changed').length;
  const done = told.some((o) => o !== 'sent');
  return (
    <Docked>
      <div ref={bar} data-comment-bar className="flex h-11 items-center gap-2 border-t border-border bg-bg px-4 text-sm">
        {n > 0 ? (
          <span className="text-fg">{`${n} pending`}</span>
        ) : done ? (
          <span className="text-fg">{`${changed} of ${told.length} changed`}</span>
        ) : (
          <>
            {send.working && <Spinner className="text-muted" />}
            {send.working && <span className="text-fg">{`${send.who} is working`}</span>}
            <span className="text-muted">{`${told.length} sent`}</span>
          </>
        )}
        <IconButton label="Previous comment" onClick={() => go(-1)}>
          <ChevronUp size={14} />
        </IconButton>
        <IconButton label="Next comment" onClick={() => go(1)}>
          <ChevronDown size={14} />
        </IconButton>
        <span className="flex-1" />
        {/* Plain while a box is open: its Add is the one blue button. */}
        {n > 0 && (
          <Button
            variant={boxes.any(view) ? 'secondary' : 'primary'}
            icon={<SendHorizontal />}
            busy={send.busy}
            onClick={() => sendAll(commenting)}
          >
            {send.label}
          </Button>
        )}
        {!n && done && <Button onClick={drafts.clearSent}>Clear</Button>}
      </div>
    </Docked>
  );
}
