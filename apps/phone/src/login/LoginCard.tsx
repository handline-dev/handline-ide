// An AI login a device misses: over the chat's message box while the agent cannot start without it, and the button of its row in Requests.
import { useNavigation } from '@react-navigation/native';
import { Download, KeyRound, Plus } from 'lucide-react-native';
import { ActivityIndicator, StyleSheet, View } from 'react-native';
import { useLoginNeed, useWrite, type LoginNeed } from '@handline/app-data';
import type { Account } from '@handline/client';
import { Button, TextButton } from '#src/ui/Button.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function LoginCard({ need }: { need: LoginNeed }) {
  const theme = useTheme();
  const { title, needs, running, failed, toolMissing } = useLoginNeed(need);
  return (
    <View style={[s.card, { backgroundColor: theme.raised }]}>
      <View style={s.line}>
        {running ? (
          <ActivityIndicator size="small" />
        ) : toolMissing ? (
          <Download size={18} color={theme.ink} />
        ) : (
          <KeyRound size={18} color={theme.ink} />
        )}
        <Txt kind="head" style={s.fill}>
          {running ? needs : title}
        </Txt>
        {running && <CancelLogin account={running} />}
      </View>
      {failed && (
        <Txt kind="sub" tone="block">
          {failed}
        </Txt>
      )}
      {!running && !toolMissing && <LoginButton need={need} />}
    </View>
  );
}

/** Opens the login's sheet; dimmed, with why, while the device is offline. */
export function LoginButton({ need }: { need: LoginNeed }) {
  const nav = useNavigation();
  const { offline } = useLoginNeed(need);
  const some = need.accounts.length > 0;
  return (
    <>
      {offline && (
        <Txt kind="sub" tone="muted">
          {offline}
        </Txt>
      )}
      <Button
        label={some ? 'Log in' : 'Add account'}
        icon={some ? KeyRound : Plus}
        tone="primary"
        disabled={!!offline}
        onPress={() => nav.navigate('Login', { need })}
      />
    </>
  );
}

export function CancelLogin({ account }: { account: Account }) {
  const cancel = useWrite('action.cancel', account.name);
  return (
    <TextButton
      label="Cancel"
      disabled={cancel.isPending}
      onPress={() => account.last_action && cancel.mutate({ id: account.last_action.id })}
    />
  );
}

const s = StyleSheet.create({
  card: { marginHorizontal: SIDE, marginBottom: 8, borderRadius: 16, padding: 12, gap: 10 },
  line: { flexDirection: 'row', alignItems: 'center', gap: 10, minHeight: 24 },
  fill: { flex: 1 },
});
