import { Image } from 'expo-image';
import {
  Book,
  Bot,
  Boxes,
  Brush,
  Code,
  Database,
  FlaskConical,
  Gamepad2,
  Globe,
  Hammer,
  Heart,
  Layers,
  Rocket,
  Server,
  Smartphone,
  Sparkles,
  Star,
  Terminal,
  type LucideIcon,
} from 'lucide-react-native';
import { StyleSheet, Text, View } from 'react-native';
import { tintOf } from '@handline/app-core/shared';
import type { Workspace } from '@handline/client';
import { series } from '@handline/tokens';
import { useTheme } from '#src/ui/theme.ts';

/** The names the daemon keeps. */
const ICONS: Record<string, LucideIcon> = {
  code: Code,
  terminal: Terminal,
  globe: Globe,
  server: Server,
  database: Database,
  phone: Smartphone,
  rocket: Rocket,
  boxes: Boxes,
  layers: Layers,
  book: Book,
  brush: Brush,
  flask: FlaskConical,
  game: Gamepad2,
  hammer: Hammer,
  heart: Heart,
  star: Star,
  sparkles: Sparkles,
  bot: Bot,
};
const SIZE = 22;

/** A workspace's square: its uploaded picture, its icon or its letter, on its colour. */
export function TeamMark({ workspace: w }: { workspace: Workspace }) {
  const theme = useTheme();
  if (w.icon?.startsWith('data:image/')) return <Image source={{ uri: w.icon }} style={s.mark} accessible={false} />;
  const Icon = ICONS[w.icon ?? ''];
  const ground = series[theme.dark ? 'dark' : 'light'][w.tint ?? tintOf(w.key)];
  return (
    <View style={[s.mark, { backgroundColor: ground }]}>
      {Icon ? <Icon size={14} color={theme.bg} /> : <Text style={[s.letter, { color: theme.bg }]}>{(w.name[0] ?? '?').toUpperCase()}</Text>}
    </View>
  );
}

const s = StyleSheet.create({
  mark: { width: SIZE, height: SIZE, borderRadius: 6, alignItems: 'center', justifyContent: 'center', overflow: 'hidden' },
  letter: { fontSize: 13, fontWeight: '700' },
});
