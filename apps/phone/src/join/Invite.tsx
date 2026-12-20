// The sheet a person invite opens in: sign in with Google or GitHub, then the name to join as. A sign-in kept from an earlier try starts
// at the name; × keeps it and the name typed, and Decline drops them. A joined invite's link is not opened again, so its name stays.
import { useNavigation } from '@react-navigation/native';
import { useEffect, useState } from 'react';
import { Alert, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';
import { handlePreview, nameFromEmail } from '@handline/app-core/devices';
import { useKept } from '@handline/app-react';
import { clusters } from '#src/shell/session.ts';
import { inviteFacts, sayInviteFailed, type InviteFacts } from '#src/join/inviting.ts';
import { GitHubMark, GoogleMark } from '#src/join/marks.tsx';
import { declineLater } from '#src/join/words.ts';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { Button } from '#src/ui/Button.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Provider = 'google' | 'github';

export function Invite({ route }: { route: { params: { link: string } } }) {
  const nav = useNavigation();
  const theme = useTheme();
  const { link } = route.params;
  const facts = inviteFacts(link);
  const close = () => nav.goBack();
  // The name the sign-in gives until the person types one.
  const [given, setGiven] = useState<string | null>(null);
  const [typedName, setName, dropName] = useKept<string | null>(`invite/${link}/name`, null);
  const name = given === null ? null : (typedName ?? given);
  const [waiting, setWaiting] = useState<Provider | null>(null);
  const [joining, setJoining] = useState(false);
  const signedIn = (email: string) => email && setGiven(nameFromEmail(email));
  useEffect(() => {
    clusters.inviteSignIn(link).then(signedIn, () => undefined); // no kept sign-in: the providers show
  }, [link]);
  const signIn = (p: Provider) => {
    setWaiting(p);
    clusters
      .inviteSignIn(link, p)
      .then(signedIn, (e: unknown) => sayInviteFailed(e, facts, { close }))
      .finally(() => setWaiting(null));
  };
  const typed = name?.trim() ?? '';
  const join = () => {
    setJoining(true);
    clusters.inviteJoin(link, typed).catch((e: unknown) => {
      setJoining(false);
      sayInviteFailed(e, facts, { close, again: join });
    });
  };
  const decline = () =>
    Alert.alert('Decline the invite?', declineLater(facts.from), [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Decline',
        style: 'destructive',
        onPress: () => {
          clusters.inviteDecline(link).then(
            () => {
              dropName();
              close();
            },
            (e: unknown) => sayInviteFailed(e, facts, { close }),
          );
        },
      },
    ]);
  const right =
    name === null ? undefined : <Button label="Join" tone="primary" busy={joining} disabled={!typed} onPress={join} style={s.join} />;
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg }]}>
      <SheetHead title={`Join ${facts.cluster}`} close={close} right={right} />
      <Txt kind="sub" tone="muted" style={s.words}>
        {[`Invited by ${facts.from}`, facts.role].filter(Boolean).join(' · ')}
      </Txt>
      {name === null ? (
        <>
          <Button
            label="Continue with Google"
            mark={<GoogleMark />}
            busy={waiting === 'google'}
            disabled={!!waiting}
            onPress={() => signIn('google')}
          />
          <Button
            label="Continue with GitHub"
            mark={<GitHubMark color={theme.ink} />}
            busy={waiting === 'github'}
            disabled={!!waiting}
            onPress={() => signIn('github')}
          />
        </>
      ) : (
        <Naming name={name} setName={setName} busy={joining} join={join} decline={decline} facts={facts} />
      )}
    </View>
  );
}

function Naming(p: {
  name: string;
  setName: (n: string) => void;
  busy: boolean;
  join: () => void;
  decline: () => void;
  facts: InviteFacts;
}) {
  const theme = useTheme();
  const typed = p.name.trim();
  return (
    <>
      <Txt kind="sub" tone="muted" style={s.label}>
        Your name
      </Txt>
      <View style={[s.field, { backgroundColor: theme.raised }]}>
        <TextInput
          accessibilityLabel="Your name"
          style={[s.input, { color: theme.ink }]}
          value={p.name}
          onChangeText={p.setName}
          autoCapitalize="words"
          autoCorrect={false}
          autoFocus
          editable={!p.busy}
          returnKeyType="join"
          onSubmitEditing={() => typed && p.join()}
        />
      </View>
      {typed ? (
        <View style={s.preview}>
          <View style={[s.face, { backgroundColor: theme.accent }]}>
            <Text style={[s.initial, { color: theme.accentInk }]}>{typed[0].toUpperCase()}</Text>
          </View>
          <Text style={[s.name, { color: theme.ink }]} numberOfLines={1}>
            {typed}
          </Text>
          <Text style={[s.handle, { color: theme.muted }]} numberOfLines={1}>
            @{handlePreview(typed)}
          </Text>
        </View>
      ) : null}
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Decline"
        hitSlop={8}
        disabled={p.busy}
        onPress={p.decline}
        style={s.decline}
      >
        <Text style={[s.declineWord, { color: theme.block }]}>Decline</Text>
      </Pressable>
    </>
  );
}

const s = StyleSheet.create({
  sheet: { paddingHorizontal: SIDE, paddingBottom: 24, gap: 12 },
  words: { paddingHorizontal: 8, marginTop: -6, marginBottom: 4 },
  join: { height: 44, paddingHorizontal: 16, alignSelf: 'flex-end' },
  label: { paddingHorizontal: 16 },
  field: { height: 50, borderRadius: 25, paddingHorizontal: 18, justifyContent: 'center', marginTop: -4 },
  input: { fontSize: 17 },
  preview: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 8 },
  face: { width: 26, height: 26, borderRadius: 13, alignItems: 'center', justifyContent: 'center' },
  initial: { fontSize: 13, fontWeight: '700' },
  name: { fontSize: 15, fontWeight: '600', flexShrink: 1 },
  handle: { fontSize: 15, flexShrink: 1 },
  decline: { alignSelf: 'center', paddingVertical: 6 },
  declineWord: { fontSize: 17, fontWeight: '500' },
});
