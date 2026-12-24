// How to get a direct line to the Mac: opened from the bar that says the phone is on the relay.
import { useNavigation } from '@react-navigation/native';
import { ExternalLink, Globe, Wifi, X, type LucideIcon } from 'lucide-react-native';
import { useStatus } from '@handline/app-data';
import { Linking, Pressable, StyleSheet, View } from 'react-native';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

// eslint-disable-next-line handline/copy -- the owner-approved words
const STEPS = ['Install Tailscale on this iPhone.', 'Sign in with the same account as on your Mac.', 'Turn it on, then come back here.'];

function SectionHead({ icon: Icon, title, hint }: { icon: LucideIcon; title: string; hint: string }) {
  const theme = useTheme();
  return (
    <View style={s.sectionHead}>
      <View style={[s.tile, { backgroundColor: theme.accentWash }]}>
        <Icon size={20} color={theme.accent} />
      </View>
      <Txt kind="head" style={s.grow}>
        {title}
      </Txt>
      <Txt kind="meta" tone="muted">
        {hint}
      </Txt>
    </View>
  );
}

export function RelaySheet() {
  const nav = useNavigation();
  const theme = useTheme();
  // A paid cluster's relay carries agent pages and ports too; live screens need a direct connection either way.
  const pages = useStatus().data?.relay_pages === true;
  // eslint-disable-next-line handline/copy -- the owner-approved words
  const lead = `${pages ? 'Live screens' : 'Agent pages, live screens and ports'} need a direct line to your Mac. Right now this iPhone reaches it through the relay.`;
  // eslint-disable-next-line handline/copy -- the owner-approved words
  const wifi = 'Join the Wi-Fi your Mac is on.';
  // eslint-disable-next-line handline/copy -- the owner-approved words
  const footer = `Through the relay you still have ${pages ? 'Chat, Requests, Tasks, Agent pages and Ports' : 'Chat, Requests and Tasks'}.`;
  const rule = [s.rule, { backgroundColor: theme.line }];
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg }]}>
      <View style={s.head}>
        <Txt kind="title" accessibilityRole="header" style={s.grow}>
          See pages from iPhone
        </Txt>
        <Pressable accessibilityRole="button" accessibilityLabel="Close" hitSlop={12} onPress={() => nav.goBack()}>
          <X size={24} color={theme.muted} />
        </Pressable>
      </View>
      <Txt tone="muted">{lead}</Txt>
      <View style={rule} />
      <View style={s.section}>
        <SectionHead icon={Wifi} title="Same Wi-Fi" hint="home, office" />
        <Txt style={s.indent}>{wifi}</Txt>
      </View>
      <View style={rule} />
      <View style={s.section}>
        <SectionHead icon={Globe} title="Tailscale" hint="anywhere, free" />
        <View style={[s.steps, s.indent]}>
          {STEPS.map((step, i) => (
            <Txt key={step}>{`${i + 1}. ${step}`}</Txt>
          ))}
        </View>
        <Pressable
          accessibilityRole="link"
          style={[s.button, s.indent, { borderColor: theme.lineStrong }]}
          onPress={() => void Linking.openURL('https://tailscale.com/download')}
        >
          <Txt tone="link">Get Tailscale</Txt>
          <ExternalLink size={16} color={theme.link} />
        </Pressable>
      </View>
      <View style={rule} />
      <Txt kind="meta" tone="muted" style={s.footer}>
        {footer}
      </Txt>
    </View>
  );
}

const s = StyleSheet.create({
  sheet: { paddingHorizontal: SIDE, paddingBottom: 32, paddingTop: 20, gap: 14 },
  head: { flexDirection: 'row', alignItems: 'center' },
  grow: { flex: 1 },
  rule: { height: StyleSheet.hairlineWidth },
  section: { gap: 10 },
  sectionHead: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  tile: { width: 30, height: 30, borderRadius: 8, alignItems: 'center', justifyContent: 'center' },
  indent: { marginLeft: 42 },
  steps: { gap: 6 },
  button: {
    flexDirection: 'row',
    alignItems: 'center',
    alignSelf: 'flex-start',
    gap: 6,
    borderWidth: 1,
    borderRadius: 10,
    paddingHorizontal: 16,
    paddingVertical: 10,
  },
  footer: { paddingTop: 2 },
});
