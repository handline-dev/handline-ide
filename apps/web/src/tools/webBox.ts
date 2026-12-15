// Where a web tab's page is drawn over its slot: its box and its layer.

/** The box a page is drawn in: its slot, or a set size centred in it, cut to the slot where it is larger. */
export function sized(r: { left: number; top: number; width: number; height: number }, size: { width: number; height: number } | null) {
  if (!size) return r;
  const width = Math.min(size.width, Math.floor(r.width));
  const height = Math.min(size.height, Math.floor(r.height));
  return { left: r.left + Math.floor((r.width - width) / 2), top: r.top + Math.floor((r.height - height) / 2), width, height };
}

/** The box of a page never laid over a slot. */
export const UNLAID = { width: 1280, height: 800 };

// Under the menus, dialogs and Settings (z-40, z-50); hidden until the loop lays it over its slot.
// White under the page, as a browser draws one that sets no background; the page's own background still covers it.
export const STYLE = { position: 'fixed', zIndex: 1, visibility: 'hidden', border: 0, background: 'white' } as const;
// Over the page, taking no click; shown only with the page.
export const MARKS = { position: 'fixed', zIndex: 2, display: 'none', pointerEvents: 'none' } as const;

/** The z-index a page takes over `slot`: just over the layer the slot is drawn in, when that layer covers the app (`data-layer-z`, as
 *  Town's does), else STYLE's, under the menus and dialogs. */
export function layerZ(slot: HTMLElement | undefined): number {
  const layer = slot?.closest<HTMLElement>('[data-layer-z]');
  return layer ? Number(layer.dataset.layerZ) + 1 : STYLE.zIndex;
}
