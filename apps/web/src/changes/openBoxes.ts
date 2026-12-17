// The comment boxes open on a place's diffs, kept with the tab by the pane and not by the file a box is in: a file far from the screen
// is not drawn, and Send all still takes the words written in it.
import { anchorOf, movedDrafts, placedRow, type DiffFile, type LineComment } from '@handline/app-core/tasks';
import { useEffect, useEffectEvent } from 'react';
import type { Commenting, Picked } from '#src/changes/DiffRows.tsx';
import type { LineDrafts } from '#src/changes/lineDrafts.ts';
import { useTabState } from '#src/persist/tabState.ts';

/** Whether a box has the focus: `opened` by a press and about to take it, `held`, or not. */
export type Active = 'opened' | 'held' | false;

interface Written {
  text: string;
  active: Active;
}

/** A box for a new comment, one per file of a diff. */
export interface NewBox extends Written {
  /** The comment without its words; its id is the box's own until it is kept. */
  on: Omit<LineComment, 'text'>;
  /** The picked rows, counted from the row of `on.at`: the diff is read again while the box is open, and the rows move with it. */
  rows?: { a: number; b: number };
}

export interface OpenBoxes {
  /** The new comments being written in the diff `view`. */
  list: (view: string) => NewBox[];
  open: (box: Pick<NewBox, 'on' | 'rows'>) => void;
  write: (id: string, to: Partial<Written>) => void;
  drop: (id: string) => void;
  /** Keeps the box's words as a draft and closes it; a box with no words stays. */
  keep: (box: NewBox) => void;
  moved: (ids: string[]) => void;
  /** The words of the draft `id` while it is edited. */
  edited: (id: string) => Written | undefined;
  edit: (id: string, to: Written) => void;
  dropEdit: (id: string) => void;
  /** Puts the words over the draft's and closes its box; with none the draft stays as it was. */
  keepEdit: (id: string) => void;
  /** Keeps every box of the diff `view` and every draft edited. One open on another diff is not on screen: it waits there. */
  keepAll: (view: string) => void;
  /** Whether one is open in the diff `view`, or on a draft. */
  any: (view: string) => boolean;
}

const without = <T>(all: Record<string, T>, key: string) => Object.fromEntries(Object.entries(all).filter(([k]) => k !== key));

export const boxId = (view: string, path: string) => `${view}:${path}`;

export function useOpenBoxes(drafts: LineDrafts): OpenBoxes {
  const [news, setNews] = useTabState<Record<string, NewBox>>(`comment-boxes:${drafts.key}`, {});
  const [edits, setEdits] = useTabState<Record<string, Written>>(`comment-edits:${drafts.key}`, {});
  const list = (view: string) => Object.values(news).filter((b) => b.on.view === view);
  const drop = (id: string) => setNews((all) => without(all, id));
  const dropEdit = (id: string) => setEdits((all) => without(all, id));
  const keep = (b: NewBox) => {
    const text = b.text.trim();
    if (!text) return;
    const { id, ...on } = b.on;
    drafts.add({ ...on, text });
    drop(id);
  };
  const keepEdit = (id: string) => {
    const text = edits[id]?.text.trim();
    if (text) drafts.edit(id, text);
    dropEdit(id);
  };
  return {
    list,
    // The words already written stay when other lines are picked.
    open: (b) => setNews((all) => ({ ...all, [b.on.id]: { ...b, text: all[b.on.id]?.text ?? '', active: 'opened' } })),
    write: (id, to) => setNews((all) => (all[id] ? { ...all, [id]: { ...all[id], ...to } } : all)),
    drop,
    keep,
    moved: (ids) =>
      setNews((all) =>
        Object.fromEntries(Object.entries(all).map(([k, b]) => [k, ids.includes(k) ? { ...b, on: { ...b.on, moved: true as const } } : b])),
      ),
    edited: (id) => edits[id],
    edit: (id, to) => setEdits((all) => ({ ...all, [id]: to })),
    dropEdit,
    keepEdit,
    keepAll: (view) => {
      list(view).forEach(keep);
      Object.keys(edits).forEach(keepEdit);
    },
    any: (view) => list(view).length > 0 || drafts.list.some((c) => edits[c.id]),
  };
}

/** What a box on the rows `p` of `file` is opened with; null when no row of them is a numbered line. */
export function boxOn(file: DiffFile, p: Picked, { view, commit }: Commenting): Pick<NewBox, 'on' | 'rows'> | null {
  const on = { id: boxId(view, file.path), path: file.path, view, ...(commit ? { commit } : {}) };
  if (p === 'file') return { on: { ...on, quote: [] } };
  const anchor = anchorOf(file.rows, p.a, p.b);
  if (!anchor?.at) return null;
  const last = placedRow(file.rows, anchor.at);
  return { on: { ...on, ...anchor }, rows: { a: Math.min(p.a - last, 0), b: Math.min(p.b - last, 0) } };
}

/** The rows the box is on in the file as it is now; 'file' for one on the whole file, or whose line is gone or reads otherwise. */
export function pickedOf(file: DiffFile, { on, rows }: NewBox): Picked {
  const last = on.at && !on.moved ? placedRow(file.rows, on.at) : -1;
  return rows && last >= 0 ? { a: last + rows.a, b: last + rows.b } : 'file';
}

/** Marks the open boxes whose line the diff shown no longer has as written, as useMovedMarked does the drafts. */
export function useMovedBoxes(boxes: OpenBoxes, view: string, files: DiffFile[] | null) {
  const open = boxes.list(view).map((b) => ({ ...b.on, text: b.text }));
  const ids = files ? movedDrafts(open, files, view).join('\n') : '';
  const mark = useEffectEvent((moved: string[]) => boxes.moved(moved));
  useEffect(() => {
    if (ids) mark(ids.split('\n'));
  }, [ids]);
}

/** Sends everything pending as one message, the words in open boxes added first. */
export function sendAll({ boxes, drafts, send, view }: Commenting) {
  if (!send || send.busy) return;
  boxes.keepAll(view);
  const all = drafts.now();
  if (all.length) send.send(all);
}
