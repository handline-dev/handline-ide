// The daemon's words for why a task waits, cut to the cause itself: the line they stand on says the rest.
const LEAD = /^(could not be woken - |waiting: )+/i;
const STARTS_BY_ITSELF = / It starts by itself when it calms down\.$/;
/** How long it has waited, which hold_reason carries at its end. */
const HELD_FOR = / \(for [^()]+\)$/;

export const waitCause = (text: string): string =>
  text.replace(HELD_FOR, '').replace(LEAD, '').replace(STARTS_BY_ITSELF, '').replace(/\.$/, '');
