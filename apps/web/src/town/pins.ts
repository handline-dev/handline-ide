// What hangs on an office's boards, easels and screens (HangPanel.tsx): what a piece holds and how many, each pin's title as the screen
// says it, and what opening it opens. The daemon checks the same (go/internal/office hang).
import { OFFICE_CATALOG } from '@handline/client';
import { attachedOf, docOf, labelOf as tabLabelOf, webOf } from '#src/layout/kinds.tsx';
import { routeOf } from '#src/layout/navigate.ts';
import type { OfficeLayout } from '#src/town/offer.ts';

export type Pin = NonNullable<OfficeLayout['pieces'][number]['pins']>[number];
export type PinKind = Pin['kind'];

/** The order the kinds are offered in. */
export const PIN_KINDS: readonly PinKind[] = ['link', 'page', 'file', 'picture'];

/** What can hang on a piece of `kind`: none for one that holds nothing. The team's board holds what a board does. */
export function holdsOf(kind: string): readonly PinKind[] {
  const piece = kind === 'teamBoard' ? 'board' : kind;
  const k = OFFICE_CATALOG.find((c) => c.piece === piece && 'holds' in c);
  const holds: readonly PinKind[] = k && 'holds' in k ? k.holds : [];
  return PIN_KINDS.filter((h) => holds.includes(h));
}

/** How many things a piece of `kind` holds: a board twelve, an easel or a screen one. */
export const mostOf = (kind: string) => (kind === 'board' || kind === 'teamBoard' ? 12 : 1);

/** The app's tab for a page of the app (`/tasks/12`); null for a path it does not open. */
export function pageOf(path: string): string | null {
  const [screen = '', id = ''] = path.replace(/^\/+/, '').split('/');
  const route = routeOf({ screen, id } as Parameters<typeof routeOf>[0]);
  return route?.to === 'page' ? route.opens : null;
}

/** A pin's name: its own title, else what it is without its raw address (a page's screen name, a link's site). */
export function titleOf(pin: Pick<Pin, 'kind' | 'ref' | 'title'>): string {
  if (pin.title?.trim()) return pin.title.trim();
  if (pin.kind === 'page') {
    const tab = pageOf(pin.ref);
    return tab ? tabLabelOf(tab) : 'Page';
  }
  if (pin.kind === 'link') {
    try {
      return new URL(pin.ref).hostname.replace(/^www\./, '');
    } catch {
      return 'Link';
    }
  }
  return pin.kind === 'picture' ? 'Picture' : 'File';
}

/** The tab `pin` opens as a page of its own: a link's, a page of the app's, a Markdown file's; null for any other file or a picture. */
export function pageTabOf(pin: Pick<Pin, 'kind' | 'ref' | 'title'>): string | null {
  if (pin.kind === 'page') return pageOf(pin.ref);
  if (pin.kind === 'link') return webOf(pin.ref);
  const title = titleOf(pin);
  return pin.kind === 'file' && /\.(md|markdown)$/i.test(title) ? docOf(pin.ref, title) : null;
}

/** What standing before `pin` opens; null for a page the app does not have. */
export const opensOf = (pin: Pick<Pin, 'kind' | 'ref' | 'title'>): string | null =>
  pageTabOf(pin) ?? (pin.kind === 'page' ? null : attachedOf(pin.ref, titleOf(pin)));

/** Why `ref` cannot hang as `kind`, said for the screen; null when it can. */
export function whyNotRef(kind: 'link' | 'page', ref: string): string | null {
  const r = ref.trim();
  if (kind === 'link') return /^https?:\/\/\S+$/i.test(r) ? null : 'Starts with https://';
  return r.startsWith('/') && pageOf(r) ? null : 'A page such as /tasks/12';
}
