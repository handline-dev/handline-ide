// Settings > You: your name and the Handline account you signed in with, then your own AI accounts.
import { ScrollView, StyleSheet, View } from 'react-native';
import { useRead } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { AiAccounts } from '#src/settings/AiAccounts.tsx';
import { Group, Label, Line } from '#src/settings/Group.tsx';
import { SIDE } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function YouScreen() {
  const me = useMe();
  const p = useRead('people.list', {}).data?.people.find((x) => x.key === me);
  return (
    <ScrollView contentContainerStyle={s.groups}>
      <View>
        <Label text="ACCOUNT" />
        <Group>
          <Line label="Name" end={<ValueText text={p?.display_name ?? ''} />} last={!p?.account} />
          {p?.account && <Line label="Handline sign-in" end={<ValueText text={p.account.email} />} last />}
        </Group>
      </View>
      <AiAccounts />
    </ScrollView>
  );
}

const ValueText = ({ text }: { text: string }) => (
  <Txt kind="meta" tone="muted" numberOfLines={1}>
    {text}
  </Txt>
);

const s = StyleSheet.create({ groups: { gap: 28, paddingTop: 12, paddingBottom: 32, paddingHorizontal: SIDE } });
