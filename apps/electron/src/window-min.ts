// The least size the app window may be resized to, as the page's layout asks (minSize).
import type { Fail } from '@handline/app-core/shared';
import { fromWindow, type Sender } from '#src/bridge.ts';

const bad = (message: string): Fail<'bad_request'> => ({ ok: false, code: 'bad_request', message });
const whole = (n: unknown): n is number => Number.isInteger(n) && (n as number) >= 0 && (n as number) <= 10000;

/** Gives `apply` the width and height the page sent, whole px from 0 to 10000, when it came from the app window. */
export function setMinSize({
  e,
  origin,
  arg,
  apply,
}: {
  e: Sender;
  origin: string;
  arg: unknown;
  apply: (width: number, height: number) => void;
}): { ok: true } | Fail<'bad_request'> {
  if (!fromWindow(e, origin)) return bad('not from the app window');
  const { width, height } = (arg ?? {}) as { width?: unknown; height?: unknown };
  if (!whole(width) || !whole(height)) return bad('minSize takes { width, height } in whole px');
  apply(width, height);
  return { ok: true };
}
