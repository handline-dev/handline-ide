// When an agent's own screen opens beside its chat by itself: only on a source the agent opened just now, and only where its chat shows.

/** `before`: the agent's sources at the last look, null at the first (a screen open already is not news). `shown`: its chat is the shown
 *  tab of a pane. `open`: a screen tab of the agent is open somewhere. 'open' opens one beside the chat, 'show' brings that tab up. */
export function screenToOpen(
  before: readonly string[] | null,
  now: readonly string[],
  { shown, open }: { shown: boolean; open: boolean },
): 'open' | 'show' | null {
  if (before === null || !shown || !now.some((s) => !before.includes(s))) return null;
  return open ? 'show' : 'open';
}
