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
import { Alert, Pressable, StyleSheet, View } from 'react-native';
import { answeredQuestion, compactionLabel, type ChatRow, type TaskCard } from '@handline/app-core/chat';
import { accountLabel } from '@handline/app-core/usage';
import { clockTime, isPerson, previewText, promptHead, runCommand, runOutcome } from '@handline/app-core/shared';
import { useAccounts, useDirectory, useNameOf, type useChatRows } from '@handline/app-data';
import type { Proposal, TranscriptItem, Working } from '@handline/client';
import { Aside, Message, Output, Said, type Replies } from '#src/chat/Said.tsx';
import type { ComponentProps } from 'react';
import { PlanCard } from '#src/chat/PlanCard.tsx';
import { Steps } from '#src/chat/Steps.tsx';
import { StateMark } from '#src/task/State.tsx';
import { RunCard } from '#src/terminal/RunCard.tsx';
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
  resend: ComponentProps<typeof Message>['resend'];
  replies: Replies;
  /** The prompt items a message of the person's answered: their words show once, as that message. */
  typed: ReadonlySet<number>;
  agent: string;
}

export function Row({ r, lines, live, resend, replies, typed, agent }: Props) {
  if ('events' in r) return <Tasks card={r} tasks={lines.tasks} />;
  if (r.kind === 'record') return <Steps key={r.id} r={r} live={live} />;
  if (r.kind === 'proposal') return <Asked p={r.proposal} />;
  if (r.kind === 'item') return <Item i={r.item} typed={typed.has(r.item.id)} agent={agent} replies={replies} />;
  const mine = isPerson(r.message.from, lines.me);
  if (!mine && !isPerson(r.message.to, lines.me)) return <Aside key={r.id} m={r.message} />;
  return <Message m={r.message} mine={mine} resend={resend} replies={replies} ran={lines.bash.get(r.message.id)} />;
}

// @sort-keys
const MAC_STATE: Record<NonNullable<TranscriptItem['macos_answered']>['state'], string> = {
  allowed: 'Allowed',
  answered: 'Answered',
  denied: 'Denied',
};

function Item({ i, typed, agent, replies }: { i: TranscriptItem; typed: boolean; agent: string; replies: Replies }) {
  const nameOf = useNameOf();
  const accounts = useAccounts().data?.accounts;
  if (i.steps?.length) return <PlanCard item={i} />;
  if (i.stopped) {
    const { title, since, ended_at: ended, detail } = i.stopped;
    const what = `${nameOf(agent)} ${title.charAt(0).toLowerCase()}${title.slice(1)}`.trim();
    return (
      <Quiet
        icon={CircleAlert}
        text={`${what} · ${clockTime(since)}${ended ? ` · working again at ${clockTime(ended)}` : ''}${detail ? ' · Details ›' : ''}`}
        onPress={detail ? () => Alert.alert(what, detail) : undefined}
      />
    );
  }
  if (i.session) return <Quiet icon={i.session.resumed ? RotateCw : FoldVertical} text={compactionLabel(i.session)} />;
  if (i.account_moved) return <Quiet icon={ArrowLeftRight} text={`Moved to ${accountLabel(accounts, i.account_moved.to)}`} />;
  // A move that did not run is the bar over the box, not a line here.
  if (i.move_failed && !i.account_moved) return null;
  if (i.tool_moved) {
    const { to, by } = i.tool_moved;
    return <Quiet icon={ArrowLeftRight} text={[`Moved to ${to}`, by && nameOf(by)].filter(Boolean).join(' · ')} />;
  }
  if (i.macos_answered) {
    const { name, state } = i.macos_answered;
    return <Quiet icon={AppWindowMac} text={`${name} · ${MAC_STATE[state]}`} />;
  }
  if (answeredQuestion(i)) return <Answered i={i} typed={typed} />;
  if (i.kind === 'bash')
    return (
      <View style={s.run}>
        <Command text={i.command ?? ''} />
        <Output of={i} />
      </View>
    );
  if (i.kind === 'reply' && i.text) return <Said i={i} replies={replies} />;
  return <Markdown text={i.text ?? ''} />;
}

/** A question once answered: its words in a quiet line; a choice picked on the card follows as the person's bubble, and words typed
 * in the box are their own message, so it says no answer then. */
function Answered({ i, typed }: { i: TranscriptItem; typed: boolean }) {
  const theme = useTheme();
  const question = i.prompt ? promptHead(i.prompt).question : null;
  const picked = !typed && i.answer?.label === 'Answered' && i.answer.note ? i.answer.note : null;
  const answer = typed || picked ? null : (i.answer?.label ?? 'Answered');
  return (
    <View style={s.answered}>
      <Quiet icon={MessageCircleQuestion} text={[question, answer].filter(Boolean).join(' · ')} />
      {picked && (
        <View style={[s.picked, { backgroundColor: theme.accentWash }]}>
          <Txt>{picked}</Txt>
        </View>
      )}
    </View>
  );
}

/** Something that happened to the conversation, in the middle between two hairlines. */
function Quiet({ icon: Icon, text, onPress }: { icon: LucideIcon; text: string; onPress?: () => void }) {
  const theme = useTheme();
  const rule = <View style={[s.rule, { backgroundColor: theme.lineStrong }]} />;
  return (
    <Pressable disabled={!onPress} onPress={onPress} style={s.quiet}>
      {rule}
      <Icon size={14} color={theme.muted} />
      <Txt kind="meta" tone="muted" numberOfLines={2} style={s.quietText}>
        {text}
      </Txt>
      {rule}
    </Pressable>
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
      {p.run?.state ? <RunCard p={p} /> : <Command text={runCommand(p)} secrets={p.run?.secrets} />}
      {end && !p.run?.state ? (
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
  const dir = useDirectory();
  const last = new Map(card.events.map((e) => [e.id, e]));
  return (
    <View style={[s.card, { borderColor: theme.line }]}>
      {[...last.values()].map((e) => {
        const id = Number(e.id.slice(1));
        const task = tasks.find((t) => t.id === id);
        const title = previewText(dir, task?.title ?? e.title);
        const line = previewText(dir, e.said ?? e.detail);
        return (
          <Pressable
            key={e.id}
            accessibilityRole="link"
            onPress={() => nav.navigate('Task', { task: id })}
            style={({ pressed }) => [s.task, pressed && { backgroundColor: theme.press }]}
          >
            {task ? <StateMark t={task} /> : <ListChecks size={18} color={theme.muted} />}
            <View style={s.fill}>
              <Txt kind="sub" bold numberOfLines={1}>
                {[e.id, title].filter(Boolean).join('  ')}
              </Txt>
              {!!line && (
                <Txt kind="meta" tone="muted" numberOfLines={2}>
                  {line}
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
  answered: { gap: 12 },
  picked: { alignSelf: 'flex-end', maxWidth: '86%', borderRadius: 20, paddingHorizontal: 14, paddingVertical: 9 },
  fill: { flex: 1 },
  run: { gap: 8 },
  end: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  quiet: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  quietText: { flexShrink: 1, textAlign: 'center' },
  rule: { flex: 1, minWidth: 16, height: StyleSheet.hairlineWidth },
  card: { borderTopWidth: StyleSheet.hairlineWidth, borderBottomWidth: StyleSheet.hairlineWidth },
  task: { flexDirection: 'row', gap: 10, paddingVertical: 10 },
});
