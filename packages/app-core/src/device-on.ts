// A push blocker clears only by a push going through, which an Off machine never does.
export function blocksTurnOn(blockers: readonly { kind: string }[]): boolean {
  return blockers.some((b) => b.kind !== 'push');
}
