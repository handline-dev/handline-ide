// The answers to a Mac's asks: one answered on another device first is a result, which the screen that pressed says itself.
import { isSettled } from '#src/errors.ts';
import type { Patch } from '#src/write-spec.ts';

export const deviceWrites: Record<string, Patch> = {
  'device.ask_decide': { asks: isSettled },
  'device.share_decide': { asks: isSettled },
};
