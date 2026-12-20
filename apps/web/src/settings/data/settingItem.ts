// One setting as settings.list gives it at one scope: its label, choices, bounds and the value in force, so a screen decides none.
import { useRead } from '@handline/app-data';
import type { CallParams } from '@handline/client';
import type { SettingItem } from '#src/settings/RegistryRow.tsx';

export type ListScope = CallParams<'settings.list'>;

/** Every setting at `scope`, in the registry's order; empty while it loads. */
export function useSettingList(scope: ListScope = {}) {
  const read = useRead('settings.list', scope);
  return { items: read.data?.settings ?? [], ready: read.isSuccess };
}

/** The setting `key` at `scope`, with its value in force (its own, else its default); undefined while it loads. */
export function useSettingItem(key: string, scope: ListScope = {}) {
  const { items, ready } = useSettingList(scope);
  const item = items.find((s) => s.key === key);
  return { item, value: item ? valueOf(item) : undefined, ready };
}

export const valueOf = (s: SettingItem): unknown => s.value ?? s.default;

/** A choice setting's choices as strings, in the registry's order. */
export const choicesOf = (s: SettingItem | undefined): string[] => (s?.choices ?? []).map(String);
