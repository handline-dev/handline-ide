import { requireNativeModule } from 'expo-modules-core';
import type { NativeLink } from '#src/native.ts';

export const Link = requireNativeModule<NativeLink>('HandlineLink');
