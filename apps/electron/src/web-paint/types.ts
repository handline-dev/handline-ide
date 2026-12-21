// The web paint types of window.handline (packages/app-core/src/web-paint.ts), read off ShellApi.
import type { ShellApi } from '@handline/app-core/shared';

/** An input event as the page gives it. */
export type PageInputEvent = Parameters<NonNullable<ShellApi['webPaintInput']>>[1];
/** What a browser does by a key the page left alone. */
export type BrowserAct = NonNullable<Extract<PageInputEvent, { type: 'keyDown' }>['act']>;
/** What a shown tab's page says. */
export type WebPaintNotice = Parameters<Parameters<NonNullable<ShellApi['onWebPaint']>>[0]>[0];
type Act = Parameters<NonNullable<ShellApi['webPaint']>>[0];
/** What the window asks of a tab's page itself, its tab name aside. */
export type PageAct =
  Extract<Act, { act: 'find' | 'stopFind' | 'edit' | 'zoom' | 'choose' }> extends infer A
    ? A extends { tab: string }
      ? Omit<A, 'tab'>
      : never
    : never;
