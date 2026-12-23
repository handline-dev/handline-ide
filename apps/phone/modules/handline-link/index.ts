import { requireNativeModule, requireNativeViewManager } from 'expo-modules-core';
import type { ViewProps } from 'react-native';
import type { NativeLink } from '#src/native.ts';
import type { NativeVoice } from '#src/voice.ts';

export const Link = requireNativeModule<NativeLink>('HandlineLink');
export const Voice = requireNativeModule<NativeVoice>('HandlineVoice');

export type DroppedFile = { uri: string; name: string; mime: string };
export const DropZone = requireNativeViewManager<ViewProps & { onDrop?: (event: { nativeEvent: { files: DroppedFile[] } }) => void }>(
  'HandlineDrop',
);

export const AgentPage = requireNativeViewManager<
  ViewProps & {
    active: boolean;
    connection: number;
    machine: string;
    url: string;
    onPageError?: (event: { nativeEvent: { message: string } }) => void;
    onPageLoaded?: () => void;
  }
>('HandlineLink');
