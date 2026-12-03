// The notices a listener takes as one union, each with its method in `kind`: the docs', the screens' and the web tabs'.

/** Listeners of one union of notices. */
interface Emits {
  emit(value: never): void;
}

/** Hands the notice to the listeners whose prefix its method starts with, as `{kind: method, ...params}`; false when none has it. */
export function emitKinded(method: string, params: unknown, by: Record<string, Emits>): boolean {
  const prefix = Object.keys(by).find((p) => method.startsWith(p));
  if (!prefix) return false;
  const to: { emit(value: object): void } = by[prefix];
  to.emit({ kind: method, ...(params as object) });
  return true;
}
