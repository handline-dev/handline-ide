// A small capsule button in a row of words.
import type { LucideIcon } from 'lucide-react-native';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Look = { label: string; icon?: LucideIcon; busy?: boolean; disabled?: boolean; primary?: boolean };

export function Pill({ onPress, ...look }: Look & { onPress: () => void }) {
  const { label, busy, disabled } = look;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ busy: !!busy, disabled: !!(busy || disabled) }}
      disabled={busy || disabled}
      hitSlop={6}
      onPress={onPress}
      style={({ pressed }) => pressed && { opacity: 0.5 }}
    >
      <PillFace {...look} />
    </Pressable>
  );
}

function PillFace({ label, icon: Icon, busy, disabled, primary }: Look) {
  const theme = useTheme();
  const ink = primary ? theme.accentInk : theme.ink;
  return (
    <View style={[s.pill, { backgroundColor: primary ? theme.accent : theme.raised, opacity: disabled ? 0.5 : 1 }]}>
      {busy ? (
        <ActivityIndicator size="small" color={ink} />
      ) : (
        <>
          {Icon && <Icon size={14} color={ink} />}
          <Txt kind="meta" bold numberOfLines={1} style={{ color: ink }}>
            {label}
          </Txt>
        </>
      )}
    </View>
  );
}

const s = StyleSheet.create({
  pill: {
    minHeight: 32,
    paddingVertical: 4,
    borderRadius: 16,
    paddingHorizontal: 12,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
    minWidth: 44,
  },
});
