// The web paint types of window.handline (packages/app-core/src/web-paint.ts), read off ShellApi.
import type { ShellApi } from '@handline/app-core/shared';

/** An input event as the page gives it. */
export type PageInputEvent = Parameters<NonNullable<ShellApi['webPaintInput']>>[1];
/** What a shown tab's page says. */
export type WebPaintNotice = Parameters<Parameters<NonNullable<ShellApi['onWebPaint']>>[0]>[0];
