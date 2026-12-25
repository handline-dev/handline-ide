// The sheet a pairing link is pasted in. A link the app was opened with is filled in, and joins only once the person presses Join. What
// is in the field is kept when the sheet is closed, until it joins.
import { StackActions, useNavigation } from '@react-navigation/native';
import { ClipboardPasteButton } from 'expo-clipboard';
import { useState } from 'react';
import { StyleSheet, TextInput, View } from 'react-native';
import { useKept } from '@handline/app-react';
import { clusters } from '#src/shell/session.ts';
import { sayFailed } from '#src/join/joining.ts';
import { COPY_ON_MAC } from '#src/join/words.ts';
import { inviteLinkOf, isPairingLink } from '#src/pairingLink.ts';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { Button } from '#src/ui/Button.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function Paste({ route }: { route: { params?: { link?: string } } }) {
  const nav = useNavigation();
  const theme = useTheme();
  const opened = route.params?.link;
  const [link, setLink, dropLink] = useKept('paste/link', '');
  // A link the app was opened with, now or while the sheet is up, takes the field.
  const [seen, setSeen] = useState<string>();
  if (opened !== seen) {
    setSeen(opened);
    if (opened) setLink(opened);
  }
  const [busy, setBusy] = useState(false);
  // A pasted invite turns into the invite sheet at once.
  const take = (text: string) => {
    const invite = inviteLinkOf(text);
    if (invite) nav.dispatch(StackActions.replace('Invite', { link: invite }));
    else setLink(text);
  };
  const ready = isPairingLink(link);
  const join = () => {
    setBusy(true);
    clusters.join(link).then(dropLink, (e: unknown) => {
      setBusy(false);
      sayFailed(e, { label: 'Try again', press: () => undefined });
    });
  };
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg }]}>
      <SheetHead
        title="Paste link"
        close={() => nav.goBack()}
        right={<Button label="Join" tone="primary" busy={busy} disabled={!ready} onPress={join} style={s.join} />}
      />
      <Txt kind="sub" tone="muted" style={s.words}>
        {COPY_ON_MAC}
      </Txt>
      {!!link.trim() && !ready && (
        <Txt kind="sub" tone="block" style={s.words}>
          Not a Handline link
        </Txt>
      )}
      <View style={[s.field, { backgroundColor: theme.raised }]}>
        <TextInput
          accessibilityLabel="Link"
          style={[s.input, { color: theme.ink }]}
          value={link}
          onChangeText={take}
          placeholder="Link"
          placeholderTextColor={theme.hint}
          autoCapitalize="none"
          autoCorrect={false}
          autoFocus
          editable={!busy}
          keyboardType="url"
          returnKeyType="join"
          onSubmitEditing={() => ready && join()}
        />
        <ClipboardPasteButton
          style={s.paste}
          acceptedContentTypes={['plain-text', 'url']}
          displayMode="iconAndLabel"
          cornerStyle="capsule"
          backgroundColor={theme.accent}
          foregroundColor={theme.accentInk}
          onPress={(got) => got.type === 'text' && take(got.text.trim())}
        />
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  sheet: { flex: 1, paddingHorizontal: SIDE, gap: 14 },
  words: { paddingHorizontal: 8 },
  join: { height: 44, paddingHorizontal: 16, alignSelf: 'flex-end' },
  field: { flexDirection: 'row', alignItems: 'center', height: 50, borderRadius: 25, paddingLeft: 18, paddingRight: 6, gap: 8 },
  input: { flex: 1, fontSize: 17 },
  paste: { width: 96, height: 38 },
});
