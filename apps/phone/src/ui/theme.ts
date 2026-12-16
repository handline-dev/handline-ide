import { useColorScheme } from 'react-native';
import { colors, scheme, type Palette } from '@handline/tokens';

export type Theme = Palette & { dark: boolean; accentWash: string };

const themes: Record<'light' | 'dark', Theme> = {
  light: { ...colors.light, dark: false, accentWash: scheme.light.accentWash },
  dark: { ...colors.dark, dark: true, accentWash: scheme.dark.accentWash },
};

export const useTheme = (): Theme => themes[useColorScheme() === 'dark' ? 'dark' : 'light'];

/** A faint ground of `colour` for words in it. */
export const wash = (colour: string) => `${colour}22`;

/** The space a screen's content keeps from its sides. */
export const SIDE = 16;
