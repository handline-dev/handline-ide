// The box a web tab's page is drawn in within its slot.

/** The box a page is drawn in: its slot, or a set size centred in it, cut to the slot where it is larger. */
export function sized(r: { left: number; top: number; width: number; height: number }, size: { width: number; height: number } | null) {
  if (!size) return r;
  const width = Math.min(size.width, Math.floor(r.width));
  const height = Math.min(size.height, Math.floor(r.height));
  return { left: r.left + Math.floor((r.width - width) / 2), top: r.top + Math.floor((r.height - height) / 2), width, height };
}

/** The box of a page no slot has shown yet. */
export const UNLAID = { width: 1280, height: 800 };
