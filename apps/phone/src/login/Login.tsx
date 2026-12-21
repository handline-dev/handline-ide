// The sheet an AI account is logged in from, on the device that misses it: Claude's code is pasted here, Codex's is typed on its page.
// The code is never kept.
import { CommonActions, useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { MenuView } from '@expo/ui/community/menu';
import { ClipboardPasteButton, setStringAsync } from 'expo-clipboard';
import { Check, ChevronDown, ExternalLink, TriangleAlert } from 'lucide-react-native';
import { useState, type ReactNode } from 'react';
import { ActivityIndicator, StyleSheet, TextInput, View } from 'react-native';
import { toolName, useLoginNeed, type LoginNeed } from '@handline/app-data';
import { port } from '@handline/app-data/port';
import type { Account } from '@handline/client';
import { useLogin } from '#src/login/useLogin.ts';
import { Button } from '#src/ui/Button.tsx';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { ToolMark } from '#src/ui/ToolMark.tsx';
import { Txt } from '#src/ui/Txt.tsx';

export function Login({ route }: StaticScreenProps<{ need: LoginNeed }>) {
  const { need } = route.params;
  const nav = useNavigation();
  const theme = useTheme();
  // This sheet's own route: a notice may have opened a chat over it.
  const close = () => nav.dispatch((state) => ({ ...CommonActions.goBack(), target: state.key }));
  const login = useLogin(need, close);
  const { accounts, device, offline } = useLoginNeed(need);
  const adding = need.accounts.length === 0;
  const picked = accounts.find((a) => a.name === login.account);
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg }]}>
      <SheetHead title={adding ? `Add ${toolName(need.vendor)} account` : `Log in on ${device}`} close={close} />
      {!adding && picked && (
        <AccountRow
          accounts={accounts}
          picked={picked}
          off={!login.run || login.busy || !!offline}
          pick={(name) => void login.pick(name)}
        />
      )}
      {need.vendor === 'codex' ? (
        <TypeCode run={login.run} offline={offline} />
      ) : (
        // A new login takes a new code.
        <PasteCode key={login.run?.id} login={login} offline={offline} done={adding ? 'Add account' : 'Log in'} />
      )}
    </View>
  );
}

type Shown = ReturnType<typeof useLogin>;

/** Who is logged in: a menu when several would do, not while a login is starting or the device is offline. */
function AccountRow({ accounts, picked, off, pick }: { accounts: Account[]; picked: Account; off: boolean; pick: (name: string) => void }) {
  const theme = useTheme();
  const many = accounts.length > 1;
  const who = (
    <View style={s.who} accessible accessibilityRole={many ? 'button' : 'text'} accessibilityLabel={`Account, ${picked.label}`}>
      <View style={s.names}>
        <Txt numberOfLines={1}>{picked.label}</Txt>
        {picked.email && (
          <Txt kind="meta" tone="muted" numberOfLines={1}>
            {picked.email}
          </Txt>
        )}
      </View>
      <ToolMark tool={picked.vendor} />
      {many && <ChevronDown size={16} color={theme.muted} />}
    </View>
  );
  return (
    <View style={[s.account, { borderColor: theme.line }]}>
      <Txt tone="muted">Account</Txt>
      {many && !off ? (
        <MenuView
          style={s.menu}
          onPressAction={({ nativeEvent }) => pick(nativeEvent.event)}
          actions={accounts.map((a) => ({ id: a.name, title: a.label, state: a.name === picked.name ? 'on' : 'off' }))}
        >
          {who}
        </MenuView>
      ) : (
        who
      )}
    </View>
  );
}

function PasteCode({ login, offline, done }: { login: Shown; offline?: string; done: string }) {
  const theme = useTheme();
  const [code, setCode] = useState('');
  const { run, busy } = login;
  const off = !run || busy || !!offline;
  // Never while the device is offline: the daemon ends a login whose code it cannot hand over.
  const send = () => void (!off && code.trim() && login.send(code.trim()));
  return (
    <>
      <Step n={1} label="Sign in and copy the code">
        <Button
          label={run ? `Open ${hostOf(run.url)}` : 'Open page'}
          icon={ExternalLink}
          busy={!run}
          onPress={() => run && port().openUrl(run.url)}
        />
      </Step>
      <Step n={2} label="Paste the code">
        <View style={[s.field, { backgroundColor: theme.raised }, off && s.dim]}>
          <TextInput
            accessibilityLabel="Code"
            style={[s.input, { color: theme.ink }]}
            value={code}
            onChangeText={setCode}
            placeholder="Code"
            placeholderTextColor={theme.hint}
            autoCapitalize="none"
            autoCorrect={false}
            editable={!off}
            returnKeyType="go"
            onSubmitEditing={send}
          />
          <View pointerEvents={off ? 'none' : 'auto'}>
            <ClipboardPasteButton
              style={s.paste}
              acceptedContentTypes={['plain-text']}
              displayMode="iconAndLabel"
              cornerStyle="capsule"
              backgroundColor={theme.accent}
              foregroundColor={theme.accentInk}
              onPress={(got) => got.type === 'text' && setCode(got.text.trim())}
            />
          </View>
        </View>
        {offline && <Offline said={offline} />}
      </Step>
      <Button label={done} icon={Check} tone="primary" busy={!run || busy} disabled={off || !code.trim()} onPress={send} />
    </>
  );
}

/** The code is copied before the page covers it; the login ends by itself once it is typed there. */
function TypeCode({ run, offline }: { run: Shown['run']; offline?: string }) {
  const code = run?.code ?? '';
  const open = () => {
    if (!run) return;
    void setStringAsync(code).then(() => port().openUrl(run.url));
  };
  return (
    <>
      <View style={s.shown}>
        <Txt selectable style={s.code}>
          {code || ' '}
        </Txt>
        <Txt kind="meta" tone="muted">
          Enter this code on the page
        </Txt>
      </View>
      <Button label="Copy code and open page" icon={ExternalLink} tone="primary" busy={!run} disabled={!!offline} onPress={open} />
      <View style={s.waiting}>
        {offline ? (
          <Offline said={offline} />
        ) : (
          <>
            <ActivityIndicator size="small" />
            <Txt kind="sub" tone="muted">
              Waiting for login
            </Txt>
          </>
        )}
      </View>
    </>
  );
}

function Offline({ said }: { said: string }) {
  const theme = useTheme();
  return (
    <View style={s.offline} accessibilityLiveRegion="polite">
      <TriangleAlert size={16} color={theme.wait} />
      <Txt kind="sub" tone="wait">
        {said}
      </Txt>
    </View>
  );
}

function Step({ n, label, children }: { n: number; label: string; children: ReactNode }) {
  const theme = useTheme();
  return (
    <View style={s.step}>
      <View style={[s.number, { borderColor: theme.lineStrong }]}>
        <Txt kind="meta" tone="muted">
          {n}
        </Txt>
      </View>
      <View style={s.doing}>
        <Txt>{label}</Txt>
        {children}
      </View>
    </View>
  );
}

const hostOf = (url: string) => url.split('/')[2] || 'page';

const s = StyleSheet.create({
  sheet: { paddingHorizontal: SIDE, paddingBottom: 24, gap: 16 },
  account: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 16, minHeight: 56, borderBottomWidth: 0.5 },
  menu: { flexShrink: 1 },
  who: { flexDirection: 'row', alignItems: 'center', gap: 10, flexShrink: 1 },
  names: { alignItems: 'flex-end', flexShrink: 1 },
  step: { flexDirection: 'row', gap: 12 },
  number: { width: 24, height: 24, borderRadius: 12, borderWidth: 1, alignItems: 'center', justifyContent: 'center' },
  doing: { flex: 1, gap: 8 },
  field: { flexDirection: 'row', alignItems: 'center', height: 50, borderRadius: 25, paddingLeft: 18, paddingRight: 6, gap: 8 },
  input: { flex: 1, fontSize: 17 },
  paste: { width: 96, height: 38 },
  dim: { opacity: 0.5 },
  offline: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  shown: { alignItems: 'center', gap: 2, paddingTop: 4 },
  code: { fontFamily: 'Menlo', fontSize: 28, lineHeight: 36, letterSpacing: 2 },
  waiting: { flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: 8, minHeight: 24 },
});
