// The shape every Requests row has: pick box, icon, title and text, and what sits under or over it.
import { UnreadDot } from '#src/ui/Dot.tsx';
import { pickGroup, type Picked } from '@handline/app-core/requests';
import { SquareArrowOutUpRight } from 'lucide-react';
import { motion } from 'framer-motion';
import { useEffect, type MouseEvent, type ReactNode } from 'react';
import { RowMenu, usePick, useRowBusy } from '#src/requests/RowMenu.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useNewTab, useOpenable } from '#src/layout/openable.tsx';
import type { Gesture } from '#src/layout/openTab.tsx';
import { spring } from '#src/motion.ts';

// The box sits at the row's left: over the icon on hover, and while rows are picked in a gap that opens beside it.
const BOX = 'absolute top-2 left-2 z-10';

/** One row. In Requests (not the Alerts popover) it can be picked: Shift+click, or its check box, over the icon on hover and left of it while
 * any row is picked, when a click picks more. A right-click opens its menu. A row dims while a write on it is on its way. */
export function Line({
  title,
  meta,
  opens,
  onOpen,
  focus,
  here,
  mark,
  icon,
  row,
  trailing,
  hint,
  lead,
  who,
  asks,
  wait,
  answers,
  below,
  onPick,
  chosen,
  word,
  peek,
  action,
}: {
  /** In a popover for noticing: no new-tab button. */
  peek?: boolean;
  /** In a popover: a button under the text, which keeps the row's width; `trailing` then sits at the title's end. */
  action?: ReactNode;
  /** Under the row's text, outside its button: links of its own. */
  below?: ReactNode;
  /** Another cluster's name, at the row's end. */
  word?: ReactNode;
  /** A plain click calls this instead of opening; `chosen` marks the shown row. */
  onPick?: () => void;
  chosen?: boolean;
  title: string;
  /** Where a click lands, shown while the pointer rests on the row. */
  hint?: string;
  meta: ReactNode;
  /** The tab the row opens; null for a row that opens no tab, only `here`. */
  opens: string | null;
  onOpen?: (how: Gesture) => void;
  focus?: () => void;
  here?: () => void;
  /** Shown at the row's end while the pointer is on it: a dismiss, or a proposal's answer. */
  trailing?: ReactNode;
  mark?: boolean;
  icon: ReactNode;
  row: Picked;
  /** In Requests' own list: the task number (or HR) in its own column, who asked after the title, the wait at the end, and answers
   * always shown under it. */
  lead?: string;
  who?: string;
  /** Beside who asks, in Your turn's colour: "2 asks" when the row holds two. */
  asks?: string;
  wait?: string;
  answers?: ReactNode;
}) {
  const pick = usePick();
  const picked = !!pick?.picked.has(row.key);
  let hinted = '';
  if (pick?.hint?.has(row.key)) hinted = 'ring-2 ring-accent ring-inset';
  else if (pick?.hint && picked) hinted = 'opacity-50';
  const rowBusy = useRowBusy();
  const busy = !!pick && rowBusy(row);
  // Select mode shows every box and makes room for it; outside it there is none.
  const picking = !!pick?.selecting;
  // While one kind is picked, the other kind dims: it cannot join this pick.
  const first = pick?.picked.values().next().value;
  const apart = !!first && pickGroup(first) !== pickGroup(row);
  // In Requests the row has its own menu (RowMenu), with the open items at its top.
  const open = useOpenable(opens, { onOpen, focus, here, menu: !pick });
  const listed = pick?.listed;
  useEffect(() => {
    if (!listed) return;
    listed.set(row.key, row);
    return () => void listed.delete(row.key);
  }, [listed, row]);
  const newTab = useNewTab(opens, { onOpen, focus, here });
  const look = busy ? 'pointer-events-none opacity-50' : apart ? 'opacity-40' : '';
  const togglePick = (e: MouseEvent<HTMLInputElement>) => {
    if (!pick) return;
    if (apart) return toast(APART, { tone: 'warning' });
    if (e.shiftKey) return pick.range(row);
    return pick.toggle(row);
  };
  const openRow = (e: MouseEvent<HTMLButtonElement>) => {
    if (pick && apart) return void toast(APART, { tone: 'warning' });
    if (onPick && !e.metaKey && !e.ctrlKey && !e.altKey) return onPick();
    open.onClick(e);
  };
  // The hover buttons sit over the row's right end: what is there (the time, the chip) steps aside while they show.
  const covered = !!((trailing && !peek) || (opens && !picking && !peek));
  const aside = covered ? 'group-hover/line:invisible group-focus-within/line:invisible' : '';
  const line = (
    // The check box sits beside the row's button, not inside it: a box in a button is no box to the keyboard.
    <div
      data-pick-key={pick ? row.key : undefined}
      className={`group/line relative flex ${lead !== undefined ? 'border-b border-border' : 'rounded-md'} ${chosen ? 'bg-selected' : 'hover:bg-hover/30'} ${hinted} ${look}`}
    >
      {picking && (
        <input
          type="checkbox"
          aria-label={`Pick ${title}`}
          checked={picked}
          onChange={() => undefined}
          // A Shift-click picks every row from the last one toggled to this one.
          onClick={togglePick}
          className={`size-4 shrink-0 accent-accent ${BOX}`}
        />
      )}
      {pick && <motion.span aria-hidden initial={false} animate={{ width: picking ? 24 : 0 }} transition={spring} className="shrink-0" />}
      <div className="flex min-w-0 flex-1 flex-col">
        <button
          type="button"
          data-enter-row
          {...open}
          // A click opens the row, picked or not: only its box picks.
          onClick={openRow}
          onAuxClick={open.onAuxClick}
          onKeyDown={open.onKeyDown}
          title={hint}
          className={`flex min-w-0 flex-1 gap-2.5 text-left ${lead === undefined ? 'px-2 py-1.5' : answers ? 'px-2 pt-3 pb-2' : 'px-2 py-3'}`}
        >
          {lead !== undefined ? (
            // A Requests row: the task number in the title's line, the text under both from the row's left edge.
            <span className="flex min-w-0 flex-1 flex-col gap-0.5">
              <span className="flex min-w-0 items-baseline gap-2">
                <span className={`grid h-lh w-4 shrink-0 self-start place-items-center `}>{icon}</span>
                {lead && <span className="shrink-0 text-muted tabular-nums">{lead}</span>}
                <span className="truncate font-medium text-fg">{title}</span>
                {who && !answers && <span className="shrink-0 text-muted">{who}</span>}
                {asks && <span className="shrink-0 text-waiting">· {asks}</span>}
                {wait && (
                  <span className={`ml-auto flex shrink-0 items-center gap-1.5 self-center pl-3 text-xs text-muted tabular-nums ${aside}`}>
                    {mark && <UnreadDot label="New" />}
                    {wait}
                  </span>
                )}
                {word && <span className={`flex shrink-0 items-center ${wait ? '' : 'ml-auto pl-3'} ${aside}`}>{word}</span>}
              </span>
              {/* The answers sit over the row's bottom-right: the text keeps their room. */}
              {answers ? (
                <span className="flex min-h-7 min-w-0 items-center gap-1.5 pr-52 pl-6.5">
                  {who && <span className="shrink-0 text-fg">{who}</span>}
                  {who && meta && <span className="shrink-0 text-muted">·</span>}
                  {meta && <span className="truncate text-muted">{meta}</span>}
                </span>
              ) : (
                meta && <span className="line-clamp-2 break-words text-muted">{meta}</span>
              )}
            </span>
          ) : (
            <>
              <span className={`relative mt-0.5 grid size-4 shrink-0 place-items-center `}>
                {icon}
                {mark && <UnreadDot className="absolute -top-0.5 -right-0.5" />}
              </span>
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className={`flex min-w-0 items-baseline gap-2 ${action ? 'pr-7' : ''}`}>
                  <span className={`text-fg ${peek ? 'line-clamp-3 break-words' : 'truncate'}`}>{title}</span>
                  {who && <span className="shrink-0 text-muted">{who}</span>}
                  {wait && <span className="ml-auto shrink-0 pl-3 text-xs text-muted tabular-nums">{wait}</span>}
                </span>
                <span className="line-clamp-2 break-words text-xs text-muted">{meta}</span>
              </span>
            </>
          )}
        </button>
        {action && <span className="flex pr-2 pb-1.5 pl-8.5">{action}</span>}
        {below}
      </div>
      {answers && <span className="absolute right-2 bottom-2 flex items-center gap-2">{answers}</span>}
      {/* In a popover there is no hover to find them by: the answers stay in view, beside the text. */}
      {peek && trailing && <span className={action ? 'absolute top-0.5 right-1.5' : 'flex shrink-0 items-center pr-1.5'}>{trailing}</span>}
      {covered && (
        <span className="absolute top-1.5 right-1.5 hidden items-center gap-1 rounded-md bg-surface group-hover/line:flex group-focus-within/line:flex">
          {trailing}
          {opens && !picking && !peek && (
            <IconButton className="size-6!" label="Open in new tab" onClick={newTab}>
              <SquareArrowOutUpRight size={14} />
            </IconButton>
          )}
        </span>
      )}
    </div>
  );
  return pick ? (
    <RowMenu row={row} open={{ opens, onOpen, focus, here }}>
      {line}
    </RowMenu>
  ) : (
    line
  );
}

/** Said when a dimmed row is clicked while the other kind is picked. */
const APART = 'One kind at a time';
