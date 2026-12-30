// How to get a direct line to the Mac: opened from the bar that says the phone is on the relay.
import { useNavigation } from '@react-navigation/native';
import { ExternalLink, Globe, Wifi, X, type LucideIcon } from 'lucide-react-native';
import { useStatus } from '@handline/app-data';
import { Linking, Pressable, ScrollView, StyleSheet, useWindowDimensions, View } from 'react-native';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

function SectionHead({ icon: Icon, title }: { icon: LucideIcon; title: string }) {
  const theme = useTheme();
  return (
    <View style={s.sectionHead}>
      <View style={[s.tile, { backgroundColor: theme.accentWash }]}>
        <Icon size={20} color={theme.accent} />
      </View>
      <Txt kind="head" style={s.grow}>
        {title}
      </Txt>
    </View>
  );
}

export function RelaySheet() {
  const nav = useNavigation();
  const theme = useTheme();
  const { height } = useWindowDimensions();
  // A paid cluster's relay carries agent pages and ports too; live screens need a direct connection either way.
  const pages = useStatus().data?.relay_pages === true;
  // eslint-disable-next-line handline/copy -- the owner-approved words
  const lead = `${pages ? 'Live screens' : 'Agent pages, live screens and ports'} need a direct line to your Mac. Right now this iPhone reaches it through the relay.`;
  // eslint-disable-next-line handline/copy -- the owner-approved words
  const wifi = 'Join the Wi-Fi your Mac is on.';
  // eslint-disable-next-line handline/copy -- the owner-approved words
  const account = 'Same account on both devices.';
  const rule = [s.rule, { backgroundColor: theme.line }];
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg, maxHeight: height * 0.85 }]}>
      <View style={s.head}>
        <Txt kind="title" accessibilityRole="header" style={s.grow}>
          See pages from iPhone
        </Txt>
        <Pressable accessibilityRole="button" accessibilityLabel="Close" hitSlop={12} onPress={() => nav.goBack()}>
          <X size={24} color={theme.muted} />
        </Pressable>
      </View>
      {/* A view of its own: the native sheet moves and resizes a scroll view that is its direct child. */}
      <View style={s.shrink} collapsable={false}>
        <ScrollView contentContainerStyle={s.content} alwaysBounceVertical={false}>
          <Txt tone="muted">{lead}</Txt>
          <View style={rule} />
          <View style={s.section}>
            <SectionHead icon={Wifi} title="Same Wi-Fi" />
            <Txt style={s.indent}>{wifi}</Txt>
          </View>
          <View style={rule} />
          <View style={s.section}>
            <SectionHead icon={Globe} title="Tailscale" />
            <Txt style={s.indent}>{account}</Txt>
          </View>
          <View style={rule} />
          {/* iOS draws a floating sheet slightly smaller than laid out: the slop keeps the tap area over 44 pt. */}
          <Pressable
            accessibilityRole="link"
            hitSlop={4}
            style={s.more}
            onPress={() => void Linking.openURL('https://handline.dev/connection')}
          >
            <Txt tone="link">Learn more</Txt>
            <ExternalLink size={16} color={theme.link} />
          </Pressable>
        </ScrollView>
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  sheet: { paddingHorizontal: SIDE, paddingTop: 20, gap: 14 },
  head: { flexDirection: 'row', alignItems: 'center' },
  grow: { flex: 1 },
  shrink: { flexShrink: 1 },
  // The space under the last row scrolls with it, so a list that goes on is cut by the sheet's edge.
  content: { gap: 14, paddingBottom: 32 },
  rule: { height: StyleSheet.hairlineWidth },
  section: { gap: 10 },
  sectionHead: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  tile: { width: 30, height: 30, borderRadius: 8, alignItems: 'center', justifyContent: 'center' },
  indent: { marginLeft: 42 },
  more: { flexDirection: 'row', alignItems: 'center', alignSelf: 'flex-start', gap: 6, minHeight: 44 },
});
