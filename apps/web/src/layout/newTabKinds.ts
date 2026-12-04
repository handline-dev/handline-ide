// What a pane's + menu offers. Pure.

type Kind<I> = { kind: string; label: string; icon?: I };

/** With an agent on screen (`who`), Terminal names it muted, as the worktree its shell opens in; with none it opens a plain shell. */
export function newTabKinds<I>({
  kinds,
  who,
  nameOf,
}: {
  kinds: Kind<I>[];
  who: string | null | undefined;
  nameOf: (key: string) => string;
}): (Kind<I> & { hint?: string })[] {
  return kinds.map((c) => (c.kind === 'newshell' ? { ...c, hint: who ? nameOf(who) : undefined } : c));
}
