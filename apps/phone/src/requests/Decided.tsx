// What the person decided, under what waits on them: a task they answered, a proposal they settled, a warning they dismissed.
import { useNavigation } from '@react-navigation/native';
import { Bell, Check, Undo2, X, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { agoOrDate, previewText } from '@handline/app-core/shared';
import { decidedSaid, proposalSaid, useDirectory, useNameOf, useProposalWords } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { RequestsDecision } from '@handline/client';
import { PROPOSAL_ICON } from '#src/requests/EndedBar.tsx';
import { Face } from '#src/ui/Face.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export const decidedKey = (d: RequestsDecision) =>
  `decided:${d.kind}:${d.task?.id ?? d.proposal?.id ?? d.request?.task ?? `${d.warning?.id}@${d.at}`}`;

type Row = { who: string | null; title: string; line: string; icon?: LucideIcon; ok?: boolean; open?: () => void };

function useRow(d: RequestsDecision): Row {
  const nav = useNavigation();
  const dir = useDirectory();
  const words = useProposalWords();
  const { task, proposal, warning, request } = d;
  if (task) {
    const { ok, line } = decidedSaid(task, (text) => previewText(dir, text));
    const icon = ok === undefined ? undefined : ok ? Check : Undo2;
    return {
      who: task.decided.asked_by ?? task.to,
      title: task.title,
      line,
      icon,
      ok,
      open: () => nav.navigate('Task', { task: task.id }),
    };
  }
  if (proposal) {
    const said = proposalSaid(proposal, (text) => previewText(dir, text));
    return {
      who: proposal.requested_by ?? proposal.agent,
      title: words.decided(proposal),
      line: said?.line ?? '',
      icon: said ? PROPOSAL_ICON[said.mark] : undefined,
      ok: said?.mark === 'ok',
      open: () => nav.navigate('Item', { row: `turn:proposal:${proposal.id}` }),
    };
  }
  if (request) {
    const word = request.state === 'done' ? 'Done' : 'Discarded';
    return {
      who: request.by,
      title: request.title,
      line: request.line ? `${word} · ${request.line}` : word,
      icon: request.state === 'done' ? Check : X,
      open: () => nav.navigate('Task', { task: request.task }),
    };
  }
  return { who: null, title: warning?.title ?? '', line: 'Dismissed' };
}

export const DecidedHeading = () => {
  const theme = useTheme();
  return (
    <View style={[s.heading, { borderColor: theme.line }]} accessibilityRole="header">
      <Txt kind="sub" bold>
        Decided
      </Txt>
    </View>
  );
};

export function DecidedRow({ d }: { d: RequestsDecision }) {
  const theme = useTheme();
  const nameOf = useNameOf();
  const now = useNow();
  const { who, title, line, icon: Icon, ok, open } = useRow(d);
  const name = who ? `${nameOf(who)} · ` : '';
  return (
    <Pressable
      accessibilityRole={open ? 'button' : undefined}
      accessibilityLabel={`${d.new ? 'New, ' : ''}${title}, ${line}`}
      disabled={!open}
      onPress={open}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      {who ? (
        <Face who={who} size={40} />
      ) : (
        <View style={s.bell}>
          <Bell size={20} color={theme.muted} />
        </View>
      )}
      <View style={s.words}>
        <View style={s.meta}>
          <Txt kind="meta" tone="muted" numberOfLines={1} style={s.shrink}>
            {`${name}${agoOrDate(d.at, now)}`}
          </Txt>
          {d.new && <View style={[s.dot, { backgroundColor: theme.accent }]} />}
        </View>
        <Txt kind="head" numberOfLines={1}>
          {title}
        </Txt>
        <View style={s.meta}>
          {Icon && <Icon size={16} color={ok ? theme.ok : theme.muted} />}
          <Txt kind="sub" tone="muted" numberOfLines={1} style={s.shrink}>
            {line}
          </Txt>
        </View>
      </View>
    </Pressable>
  );
}

const s = StyleSheet.create({
  heading: { paddingHorizontal: SIDE, paddingTop: 24, paddingBottom: 8, borderBottomWidth: StyleSheet.hairlineWidth },
  row: { flexDirection: 'row', gap: 12, paddingHorizontal: SIDE, paddingVertical: 12, borderBottomWidth: StyleSheet.hairlineWidth },
  bell: { width: 40, height: 40, alignItems: 'center', justifyContent: 'center' },
  words: { flex: 1, gap: 2 },
  meta: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  shrink: { flexShrink: 1 },
  dot: { width: 8, height: 8, borderRadius: 4 },
});
