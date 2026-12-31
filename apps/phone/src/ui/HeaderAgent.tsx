import { StyleSheet, View } from 'react-native';
import { ACTIVITY_WORD } from '@handline/app-core/shared';
import { useNameOf, useRead, useTagOf } from '@handline/app-data';
import { useActivity } from '#src/chat/Agents.tsx';
import { BarButton } from '#src/ui/BarButton.tsx';
import { Face } from '#src/ui/Face.tsx';
import { NameTxt } from '#src/ui/NameTxt.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** An agent in a screen's header: its face and name over `line`, or over what it does. */
export function HeaderAgent({
  who,
  line,
  open,
  opens = 'Chat with',
}: {
  who: string | null;
  line?: string;
  open?: () => void;
  opens?: string;
}) {
  const theme = useTheme();
  const nameOf = useNameOf();
  const tagOf = useTagOf();
  const helper = !!who && tagOf(who) !== nameOf(who);
  // Helpers too, which useAgents leaves out.
  const agent = useRead('agents.list', {}).data?.agents.find((a) => a.key === who);
  const act = useActivity(agent);
  const shown = (
    <>
      {who && <Face who={who} size={32} state={agent} />}
      <View>
        <View style={s.line}>
          {helper && (
            <View style={[s.helper, { borderColor: theme.line }]}>
              <Txt kind="meta" tone="muted">
                Helper
              </Txt>
            </View>
          )}
          {who ? (
            <NameTxt width={104} kind="head" numberOfLines={1} style={s.name}>
              {tagOf(who)}
            </NameTxt>
          ) : (
            <Txt kind="head" numberOfLines={1} style={s.name}>
              Handline
            </Txt>
          )}
        </View>
        <View style={s.line}>
          <Txt kind="meta" tone="muted" numberOfLines={1}>
            {line ?? (agent ? ACTIVITY_WORD[act] : '\u00a0')}
          </Txt>
        </View>
      </View>
    </>
  );
  if (open && who)
    return (
      <BarButton label={`${opens} ${tagOf(who)}`} onPress={open} style={s.row}>
        {shown}
      </BarButton>
    );
  return (
    <View accessible accessibilityRole="header" style={s.row}>
      {shown}
    </View>
  );
}

const s = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  name: { maxWidth: 170, lineHeight: 20 },
  line: { flexDirection: 'row', alignItems: 'center', gap: 5 },
  helper: { borderWidth: StyleSheet.hairlineWidth, borderRadius: 4, paddingHorizontal: 4 },
});
