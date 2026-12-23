import type { LucideIcon } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { ActivityIndicator, Keyboard, Pressable, StyleSheet, Text, type StyleProp, type ViewStyle } from 'react-native';
import { useTheme, type Theme } from '#src/ui/theme.ts';

type Tone = 'primary' | 'danger' | 'plain' | 'overCamera';
const look = (t: Theme, tone: Tone): { ground: string; ink: string } => {
  if (tone === 'primary') return { ground: t.accent, ink: t.accentInk };
  if (tone === 'danger') return { ground: t.block, ink: '#ffffff' };
  if (tone === 'overCamera') return { ground: '#ffffff33', ink: '#ffffff' };
  return { ground: t.raised, ink: t.ink };
};

/** Disabled, a filled button loses its colour, which means it can be pressed; the others fade. */
const greys = (tone: Tone) => tone === 'primary' || tone === 'danger';

interface Press {
  label: string;
  icon?: LucideIcon;
  /** A brand's own mark, drawn in its colours, in place of an icon. */
  mark?: ReactNode;
  onPress: () => void;
  /** Pressed and held: runs in place of the press. */
  onHold?: () => void;
  tone?: Tone;
  busy?: boolean;
  disabled?: boolean;
  style?: StyleProp<ViewStyle>;
}

/** A capsule 50 high, its icon beside its word. */
export function Button({ label, icon: Icon, mark, onPress, onHold, tone = 'plain', busy = false, disabled = false, style }: Press) {
  const theme = useTheme();
  const off = disabled && !busy;
  const { ground, ink } = off && greys(tone) ? { ground: theme.raised, ink: theme.muted } : look(theme, tone);
  const press = () => {
    Keyboard.dismiss(); // an action is done: the card acted on comes into view, not the keyboard
    onPress();
  };
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ busy, disabled: busy || disabled }}
      disabled={busy || disabled}
      onPress={press}
      onLongPress={onHold}
      style={({ pressed }) => [s.capsule, { backgroundColor: ground, opacity: pressed || (off && !greys(tone)) ? 0.5 : 1 }, style]}
    >
      {busy ? <ActivityIndicator color={ink} /> : (mark ?? (Icon && <Icon size={20} color={ink} />))}
      <Text numberOfLines={1} style={[s.word, { color: ink }]}>
        {label}
      </Text>
    </Pressable>
  );
}

/** A round button of an icon alone; `label` says it to a screen reader. */
export function RoundButton({
  label,
  icon: Icon,
  onPress,
  tone = 'plain',
  size = 50,
  solid = false,
  disabled = false,
  ...own
}: RoundPress) {
  const theme = useTheme();
  const grey = disabled && greys(tone);
  const its = look(theme, tone);
  const ground = grey ? theme.raised : (own.ground ?? its.ground);
  const ink = grey ? theme.muted : (own.ink ?? its.ink);
  if (!Icon) return null;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled }}
      disabled={disabled}
      hitSlop={size < 44 ? (44 - size) / 2 : 0}
      onPress={onPress}
      style={({ pressed }) => [
        s.round,
        { width: size, height: size, backgroundColor: ground, opacity: pressed || (disabled && !grey) ? 0.5 : 1 },
      ]}
    >
      <Icon size={size < 44 ? 20 : 22} color={ink} fill={solid ? ink : 'none'} />
    </Pressable>
  );
}
type RoundPress = Pick<Press, 'label' | 'icon' | 'onPress' | 'tone' | 'disabled'> & {
  size?: number;
  ground?: string;
  ink?: string;
  solid?: boolean;
};

/** A word that acts: in a header, or beside what failed. */
export function TextButton({ label, onPress, disabled = false }: Pick<Press, 'label' | 'onPress' | 'disabled'>) {
  const theme = useTheme();
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} hitSlop={12} disabled={disabled} onPress={onPress}>
      <Text style={[s.word, { color: disabled ? theme.hint : theme.link }]}>{label}</Text>
    </Pressable>
  );
}

const s = StyleSheet.create({
  capsule: {
    height: 50,
    borderRadius: 25,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
    paddingHorizontal: 18,
  },
  word: { fontSize: 17, fontWeight: '600' },
  round: { borderRadius: 999, alignItems: 'center', justifyContent: 'center' },
});
