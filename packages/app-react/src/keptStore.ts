// What a person set on a screen and has not saved, held in memory for the app session under `<scope>/<name>`: the scope is the view a
// tab shows, or a name a container without a tab gives (a settings page, a modal). The newest MAX values are held. A secret value is
// held here only: it is never written anywhere, and goes once no tab shows its view (sweep) or when it is cleared.

const MAX = 500;

export type KeptStore = ReturnType<typeof keptStore>;

export function keptStore(max = MAX) {
  const held = new Map<string, unknown>();
  const secrets = new Set<string>();
  const drop = (key: string) => {
    held.delete(key);
    secrets.delete(key);
  };
  return {
    has: (key: string) => held.has(key),
    /** The value under `key`, which becomes the newest. */
    get<T>(key: string): T | undefined {
      if (!held.has(key)) return undefined;
      const v = held.get(key) as T;
      held.delete(key);
      held.set(key, v);
      return v;
    },
    set(key: string, value: unknown, { secret = false } = {}) {
      held.delete(key);
      held.set(key, value);
      if (secret) secrets.add(key);
      if (held.size > max) drop(held.keys().next().value!);
    },
    drop,
    /** Drops every value held under `scope` (a closed modal's). */
    dropScope(scope: string) {
      for (const key of [...held.keys()]) if (key.startsWith(`${scope}/`)) drop(key);
    },
    count: () => held.size,
    /** Drops every secret whose scope no tab shows: `live` holds the tab ids and what each tab opens. */
    sweep(live: ReadonlySet<string>) {
      for (const key of [...secrets]) {
        const scope = key.slice(0, key.lastIndexOf('/'));
        const opens = scope.slice(scope.indexOf('|') + 1);
        if (!live.has(scope) && !(scope.includes('|') && live.has(opens))) drop(key);
      }
    },
    clear() {
      held.clear();
      secrets.clear();
    },
  };
}
