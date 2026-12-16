// The px widths of a town window's columns, so a window that grows by a column, or gives one back, leaves the others as wide as they were.
import { holds, panes, shownRatio, type Node, type Size } from '#src/layout/tree.ts';

const NO_LEAST: Size = { w: 0, h: 0 };

/** How wide each pane of `root` is in a window `width` px wide, by its id; `min`: the least a pane is drawn at. */
export function columnsOf(root: Node, width: number, min = NO_LEAST): Map<string, number> {
  if (root.kind === 'pane') return new Map([[root.id, width]]);
  if (root.axis === 'y') return new Map([...columnsOf(root.a, width, min), ...columnsOf(root.b, width, min)]);
  const room = Math.max(0, width - 1); // less the divider
  const a = room * shownRatio(root, room, min);
  return new Map([...columnsOf(root.a, a, min), ...columnsOf(root.b, room - a, min)]);
}

/** Where pane `id`'s left edge is in `root` with its panes at `widths`, in px. */
export function leftOf(root: Node, id: string, widths: ReadonlyMap<string, number>): number {
  if (root.kind === 'pane') return 0;
  if (holds(root.a, id)) return leftOf(root.a, id, widths);
  return (root.axis === 'x' ? widthOf(root.a, widths) + 1 : 0) + leftOf(root.b, id, widths);
}

/** Whether panes `a` and `b` are the two halves of one stack, so either takes the whole of it as the other goes. */
export const stacked = (root: Node, a: string, b: string): boolean =>
  root.kind === 'split' &&
  ((root.axis === 'y' && [root.a.id, root.b.id].every((id) => id === a || id === b)) || stacked(root.a, a, b) || stacked(root.b, a, b));

/** A layout as wide as `w`; `heir`: the pane that took the place of one gone from a stack, whose column is still there. */
type Fitted = { root: Node; w: number; heir: string | null };

/** `root`, `width` px wide, without pane `id`: narrower by its column, the columns beside it as wide as they were. */
export function without({ root, id, width, min = NO_LEAST }: { root: Node; id: string; width: number; min?: Size }): Fitted {
  if (root.kind === 'pane') return { root, w: width, heir: null };
  const room = Math.max(0, width - 1);
  const wideA = root.axis === 'x' ? room * shownRatio(root, room, min) : width;
  const wideB = root.axis === 'x' ? room - wideA : width;
  if (root.a.id === id || root.b.id === id) {
    const [rest, w] = root.a.id === id ? [root.b, wideB] : [root.a, wideA];
    return { root: rest, w, heir: root.axis === 'y' ? panes(rest)[0].id : null };
  }
  const a = without({ root: root.a, id, width: wideA, min });
  const b = without({ root: root.b, id, width: wideB, min });
  const next = { ...root, a: a.root, b: b.root };
  const heir = a.heir ?? b.heir;
  if (root.axis === 'y') return { root: next, w: holds(root.a, id) ? a.w : b.w, heir };
  return { root: a.w + b.w > 0 ? { ...next, ratio: a.w / (a.w + b.w) } : next, w: a.w + b.w + 1, heir };
}

/** `root` with its dividers where `like`, of the same splits, has them. */
export function dividedAs(root: Node, like: Node): Node {
  if (root.kind === 'pane' || like.kind === 'pane' || root.id !== like.id) return root;
  return { ...root, ratio: like.ratio, a: dividedAs(root.a, like.a), b: dividedAs(root.b, like.b) };
}

/** How wide `root` is with its panes at `widths`: side by side they add up with the 1px divider, stacked the widest counts. */
export function widthOf(root: Node, widths: ReadonlyMap<string, number>): number {
  if (root.kind === 'pane') return widths.get(root.id) ?? 0;
  const a = widthOf(root.a, widths);
  const b = widthOf(root.b, widths);
  return root.axis === 'x' ? a + b + 1 : Math.max(a, b);
}

/** `root` with each divider between columns where `widths` puts it. */
export function sized(root: Node, widths: ReadonlyMap<string, number>): Node {
  if (root.kind === 'pane') return root;
  const next = { ...root, a: sized(root.a, widths), b: sized(root.b, widths) };
  if (root.axis === 'y') return next;
  const a = widthOf(root.a, widths);
  const b = widthOf(root.b, widths);
  return a + b > 0 ? { ...next, ratio: a / (a + b) } : next;
}
