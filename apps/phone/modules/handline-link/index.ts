import { requireNativeModule, type EventSubscription } from 'expo-modules-core';

type Events = {
  message: (e: { conn: number; data: string }) => void;
  closed: (e: { conn: number; why: string }) => void;
};

interface HandlineLink {
  joined(): boolean;
  join(link: string, name: string): Promise<string>;
  connect(): Promise<string>;
  send(conn: number, data: string): Promise<void>;
  close(conn: number): void;
  ways(): string;
  setDirectDown(down: boolean): void;
  sinceStart(): number;
  framesStart(): void;
  frames(): string;
  addListener<E extends keyof Events>(event: E, listener: Events[E]): EventSubscription;
}

export const Link = requireNativeModule<HandlineLink>('HandlineLink');
