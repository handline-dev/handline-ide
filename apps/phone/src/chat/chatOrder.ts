// How the Chats list is ordered, kept on the phone and shared by the list and its menu.
import Storage from 'expo-sqlite/kv-store';
import { useSyncExternalStore } from 'react';

export type ChatOrder = 'newest' | 'workspace';
const KEY = 'chats.order';
const listeners = new Set<() => void>();

const read = (): ChatOrder => (Storage.getItemSync(KEY) === 'workspace' ? 'workspace' : 'newest');
const subscribe = (run: () => void) => {
  listeners.add(run);
  return () => void listeners.delete(run);
};

export function setChatOrder(order: ChatOrder) {
  Storage.setItemSync(KEY, order);
  listeners.forEach((run) => run());
}

export const useChatOrder = (): ChatOrder => useSyncExternalStore(subscribe, read);
