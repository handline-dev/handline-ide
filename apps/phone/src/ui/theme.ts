import { DynamicColorIOS, useColorScheme } from 'react-native';
import { colors, scheme, type Palette } from '@handline/tokens';

export type Theme = Palette & { dark: boolean; accentWash: string };

const themes: Record<'light' | 'dark', Theme> = {
  light: { ...colors.light, dark: false, accentWash: scheme.light.accentWash },
  dark: { ...colors.dark, dark: true, accentWash: scheme.dark.accentWash },
};

export const useTheme = (): Theme => themes[useColorScheme() === 'dark' ? 'dark' : 'light'];

/** The ink of words typed in a box of several lines. iOS itself turns it with the phone's look: with a Korean keyboard, or an
 *  emoji in the words, React Native leaves the words already typed in the colour they were typed in. */
export const typedInk = DynamicColorIOS({ light: colors.light.ink, dark: colors.dark.ink });

/** A faint ground of `colour` for words in it. */
export const wash = (colour: string) => `${colour}22`;

/** The space a screen's content keeps from its sides. */
export const SIDE = 16;
