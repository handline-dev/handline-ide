// One row of a chat, as app-core groups them.
import { useNavigation } from '@react-navigation/native';
import {
  AppWindowMac,
  ArrowLeftRight,
  Check,
  CircleAlert,
  FoldVertical,
  ListChecks,
  MessageCircleQuestion,
  RotateCw,
  X,
  type LucideIcon,
} from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { answeredQuestion, compactionLabel, type ChatRow, type TaskCard } from '@handline/app-core/chat';
import { accountLabel } from '@handline/app-core/usage';
import { isPerson, promptHead, runCommand, runOutcome } from '@handline/app-core/shared';
import { useAccounts, useNameOf, type useChatRows } from '@handline/app-data';
import type { Proposal, TranscriptItem, Working } from '@handline/client';
import { Aside, Message, Output } from '#src/chat/Said.tsx';
import { Steps } from '#src/chat/Steps.tsx';
import { Command, ProposalBar } from '#src/requests/ProposalAsk.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type Lines = ReturnType<typeof useChatRows>;
export const rowKey = (r: ChatRow) => ('events' in r ? r.id : `${r.kind}:${r.id}`);

interface Props {
  r: ChatRow;
  lines: Pick<Lines, 'me' | 'tasks' | 'bash'>;
  live?: Working;
  resend: { retry: (id: number) => void; discard: (id: number) => void };
}

export function Row({ r, lines, live, resend }: Props) {
  if ('events' in r) return <Tasks card={r} tasks={lines.tasks} />;
  if (r.kind === 'record') return <Steps r={r} live={live} />;
  if (r.kind === 'proposal') return <Asked p={r.proposal} />;
  if (r.kind === 'item') return <Item i={r.item} />;
  const mine = isPerson(r.message.from, lines.me);
  if (!mine && !isPerson(r.message.to, lines.me)) return <Aside m={r.message} />;
  return <Message m={r.message} mine={mine} resend={resend} ran={lines.bash.get(r.message.id)} />;
}

// @sort-keys
const MAC_STATE: Record<NonNullable<TranscriptItem['macos_answered']>['state'], string> = {
  allowed: 'Allowed',
  answered: 'Answered',
  denied: 'Denied',
};

function Item({ i }: { i: TranscriptItem }) {
  const nameOf = useNameOf();
  const accounts = useAccounts().data?.accounts;
  if (i.session) return <Quiet icon={i.session.resumed ? RotateCw : FoldVertical} text={compactionLabel(i.session)} />;
  if (i.account_moved) return <Quiet icon={ArrowLeftRight} text={`Moved to ${accountLabel(accounts, i.account_moved.to)}`} />;
  if (i.move_failed)
    return <Quiet icon={CircleAlert} text={`Did not move to ${accountLabel(accounts, i.move_failed.to)} · ${i.move_failed.reason}`} />;
  if (i.tool_moved) {
    const { to, by } = i.tool_moved;
    return <Quiet icon={ArrowLeftRight} text={[`Moved to ${to}`, by && nameOf(by)].filter(Boolean).join(' · ')} />;
  }
  if (i.macos_answered) {
    const { name, state } = i.macos_answered;
    return <Quiet icon={AppWindowMac} text={`${name} · ${MAC_STATE[state]}`} />;
  }
  if (answeredQuestion(i)) {
    const question = i.prompt ? promptHead(i.prompt).question : null;
    const answer = i.answer?.label === 'Answered' && i.answer.note ? i.answer.note : i.answer?.label;
    return <Quiet icon={MessageCircleQuestion} text={[question, answer ?? 'Answered'].filter(Boolean).join(' · ')} />;
  }
  if (i.kind === 'bash')
    return (
      <View style={s.run}>
        <Command text={i.command ?? ''} />
        <Output of={i} />
      </View>
    );
  return <Markdown text={i.text ?? ''} />;
}

/** Something that happened to the conversation, in the middle between two hairlines. */
function Quiet({ icon: Icon, text }: { icon: LucideIcon; text: string }) {
  const theme = useTheme();
  const rule = <View style={[s.rule, { backgroundColor: theme.lineStrong }]} />;
  return (
    <View style={s.quiet}>
      {rule}
      <Icon size={14} color={theme.muted} />
      <Txt kind="meta" tone="muted" numberOfLines={2} style={s.quietText}>
        {text}
      </Txt>
      {rule}
    </View>
  );
}

/** A command the agent asks the person to run; once answered, how it ended. */
function Asked({ p }: { p: Proposal }) {
  const theme = useTheme();
  const end = runOutcome(p);
  const bad = end?.mark === 'fail' || end?.mark === 'denied';
  const Mark = bad ? X : end?.mark === 'running' ? RotateCw : Check;
  return (
    <View style={s.run}>
      <Txt kind="sub" tone="muted">
        {end ? 'Asked you to run' : 'Asks you to run'}
      </Txt>
      <Command text={runCommand(p)} secrets={p.run?.secrets} />
      {end ? (
        <View style={s.end}>
          <Mark size={16} color={bad ? theme.block : theme.muted} />
          <Txt kind="sub" tone={bad ? 'block' : 'muted'}>
            {end.word}
          </Txt>
        </View>
      ) : (
        <ProposalBar id={p.id} worktrees={{}} flush />
      )}
    </View>
  );
}

/** The tasks of a stretch of work, each with what last happened to it. */
function Tasks({ card, tasks }: { card: TaskCard; tasks: Lines['tasks'] }) {
  const nav = useNavigation();
  const theme = useTheme();
  const last = new Map(card.events.map((e) => [e.id, e]));
  return (
    <View style={[s.card, { borderColor: theme.line }]}>
      {[...last.values()].map((e) => {
        const id = Number(e.id.slice(1));
        const title = tasks.find((t) => t.id === id)?.title ?? e.title;
        return (
          <Pressable
            key={e.id}
            accessibilityRole="link"
            onPress={() => nav.navigate('Task', { task: id })}
            style={({ pressed }) => [s.task, pressed && { backgroundColor: theme.press }]}
          >
            <ListChecks size={18} color={theme.muted} />
            <View style={s.fill}>
              <Txt kind="sub" bold numberOfLines={1}>
                {[e.id, title].filter(Boolean).join('  ')}
              </Txt>
              {!!(e.said ?? e.detail) && (
                <Txt kind="meta" tone="muted" numberOfLines={2}>
                  {e.said ?? e.detail}
                </Txt>
              )}
            </View>
          </Pressable>
        );
      })}
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  run: { gap: 8 },
  end: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  quiet: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  quietText: { flexShrink: 1, textAlign: 'center' },
  rule: { flex: 1, minWidth: 16, height: StyleSheet.hairlineWidth },
  card: { borderTopWidth: StyleSheet.hairlineWidth, borderBottomWidth: StyleSheet.hairlineWidth },
  task: { flexDirection: 'row', gap: 10, paddingVertical: 10 },
});
