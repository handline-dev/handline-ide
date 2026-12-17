// The person's own order of workspaces (NavPrefs.workspace_order).

/** The workspaces in the person's order; one not in it (a new one) after those that are, as given. */
export function inWorkspaceOrder<W extends { key: string }>(workspaces: readonly W[], order: readonly string[]): W[] {
  const place = new Map(order.map((key, i) => [key, i]));
  const at = (w: W) => place.get(w.key) ?? order.length;
  return [...workspaces].sort((a, b) => at(a) - at(b));
}
