import { useNavigation } from '@react-navigation/native';
import { Image } from 'expo-image';
import { ChevronRight, Globe, Smartphone } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { SAME_NETWORK_ONLY } from '@handline/client';
import { actWord, useOpenedPage, useScreen } from '@handline/app-data';
import { nameOf, useAgentScreen, type Shown } from '#src/browser/useAgentScreen.ts';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const THUMB_WIDE = 56;
const THUMB_HIGH = 40;

/** The row over an agent's message box while it uses a page or a simulator: a live thumbnail and what it does; a press opens it full
 *  screen. */
export function BrowserRow({ agent, source }: { agent: string; source: Shown }) {
  const nav = useNavigation();
  const theme = useTheme();
  const screen = useAgentScreen(agent, source);
  const opened = useOpenedPage();
  // in_use lingers for a while after a stop.
  const shown =
    !!screen &&
    !screen.stopped &&
    (screen.in_use || screen.holder?.kind === 'device' || (source === 'browser' && opened.page?.agent === agent));
  const watched = useScreen(agent, shown ? source : null);
  if (!shown) return null;
  const relay = watched.failed === SAME_NETWORK_ONLY;
  const open = () => {
    if (source === 'browser') opened.dismiss();
    if (relay) nav.navigate('Relay');
    else nav.navigate('Browser', { agent, source });
  };
  const doing = screen.in_use ? actWord(watched.act?.kind) : 'waits for you';
  const by = watched.holder?.kind === 'device' ? 'You have it' : doing;
  const frame = watched.frame;
  const name = nameOf(source, screen);
  const Icon = source === 'sim' ? Smartphone : Globe;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={relay ? `${name}, same network only` : source === 'sim' ? `Open ${name}` : 'Open the browser'}
      onPress={open}
      style={[s.row, { borderColor: theme.line, backgroundColor: theme.bg }]}
    >
      <View style={[s.thumb, { borderColor: relay ? theme.line : theme.accent, backgroundColor: theme.raised }]}>
        {frame && !relay ? (
          <Image source={{ uri: `data:image/jpeg;base64,${frame.data}` }} contentFit="cover" contentPosition="top" style={s.picture} />
        ) : (
          <View style={s.fill}>
            <Icon size={18} color={theme.muted} />
          </View>
        )}
      </View>
      <Txt numberOfLines={1} style={s.words}>
        <Txt bold>{name}</Txt>
        <Txt tone="muted">{relay ? ' · same network only' : ` · ${by}`}</Txt>
      </Txt>
      <ChevronRight size={18} color={theme.muted} />
    </Pressable>
  );
}

const s = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    marginHorizontal: SIDE,
    marginBottom: 8,
    padding: 6,
    paddingRight: 12,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 18,
  },
  thumb: { width: THUMB_WIDE, height: THUMB_HIGH, borderRadius: 8, borderWidth: 2, overflow: 'hidden' },
  fill: { flex: 1, alignItems: 'center', justifyContent: 'center' },
  picture: { width: THUMB_WIDE - 4, height: THUMB_HIGH - 4 },
  words: { flex: 1 },
});
