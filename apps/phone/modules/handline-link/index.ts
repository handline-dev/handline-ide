import { requireNativeModule } from 'expo-modules-core';
import type { NativeLink } from '#src/native.ts';
import type { NativeVoice } from '#src/voice.ts';

export const Link = requireNativeModule<NativeLink>('HandlineLink');
export const Voice = requireNativeModule<NativeVoice>('HandlineVoice');
