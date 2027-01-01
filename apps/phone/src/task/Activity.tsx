// One line of what was said and done on a task: a comment under its writer, or an event in words beside its round mark.
import { Check, CircleDot, CircleHelp, Hand, Pencil, Play, Send, Trash2, Undo2, UserRound } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import { verdictWord } from '@handline/app-core/tasks';
import { agoOrDate, isPerson, runCommand, runOutcome } from '@handline/app-core/shared';
import { useDirectoryReady, useNameOf } from '@handline/app-data';
import { useMe, useNow } from '@handline/app-react';
import { Command, ProposalBar } from '#src/requests/ProposalAsk.tsx';
import { taskLayout } from '#src/task/Shape.tsx';
import { namesIn, type ThreadItem } from '#src/task/thread.ts';
import { AgentLink } from '#src/ui/AgentLink.tsx';
import { Face } from '#src/ui/Face.tsx';
import { FileLinks } from '#src/ui/FileLinks.tsx';
import { Fold } from '#src/ui/Fold.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { NameTxt } from '#src/ui/NameTxt.tsx';
import { Thumbs } from '#src/ui/Pictures.tsx';
import { SkeletonBar } from '#src/ui/Skeleton.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const EVENT_ICON = { Hand, UserRound, Check, Trash2, Pencil, Undo2, Send, Play, CircleDot };

/** `asks`: a command here waits on the person. `brief`: its words show whole under an event's line, as a question's do; a handoff's are cut. */
export function Activity({ i, asks, brief }: { i: ThreadItem; asks: boolean; brief?: boolean }) {
  return i.kind === 'event' ? <Event i={i} brief={brief} /> : <Said i={i} asks={asks} />;
}

function Event({ i, brief }: { i: ThreadItem; brief?: boolean }) {
  const theme = useTheme();
  const now = useNow();
  const named = useDirectoryReady();
  const Icon = EVENT_ICON[i.icon ?? 'CircleDot'];
  const showNote = brief || i.icon === 'Hand' || i.icon === 'Check' || i.icon === 'Trash2';
  return (
    <View style={[taskLayout.item, { borderColor: theme.line }]}>
      <View style={[s.mark, { backgroundColor: theme.raised }]}>
        <Icon size={14} color={theme.muted} />
      </View>
      <View style={taskLayout.said}>
        <Txt kind="sub" tone="muted" style={taskLayout.line}>
          {namesIn(i.line, i.names).map((x, at) =>
            x.name && !named && x.text !== 'You' ? (
              <SkeletonBar key={at} width={72} height={12} />
            ) : (
              <Txt key={at} kind="sub" tone="muted" bold={x.name}>
                {x.text}
              </Txt>
            ),
          )}
          <Txt kind="meta" tone="muted">{`  ${agoOrDate(i.at, now)}`}</Txt>
        </Txt>
        {showNote && !!i.note.trim() && <Markdown text={i.note} />}
        {i.icon === 'UserRound' && !!i.note.trim() && <Fold text={i.note} />}
      </View>
    </View>
  );
}

function Said({ i, asks }: { i: ThreadItem; asks: boolean }) {
  const me = useMe();
  const theme = useTheme();
  const nameOf = useNameOf();
  const now = useNow();
  return (
    <View style={[taskLayout.item, { borderColor: theme.line }]}>
      <AgentLink who={i.who} style={s.face}>
        <Face who={i.who} size={28} />
      </AgentLink>
      <View style={taskLayout.said}>
        <View style={s.by}>
          <AgentLink who={i.who} style={s.shrink}>
            <NameTxt known={isPerson(i.who, me)} kind="head" numberOfLines={1}>
              {isPerson(i.who, me) ? 'You' : nameOf(i.who)}
            </NameTxt>
          </AgentLink>
          <Txt kind="meta" tone="muted">
            {agoOrDate(i.at, now)}
          </Txt>
          {asks && (
            <View style={s.asks}>
              <CircleHelp size={16} color={theme.wait} />
              <Txt kind="meta" tone="wait" bold>
                Asks you
              </Txt>
            </View>
          )}
        </View>
        {i.verdict && <Verdict ok={i.verdict.ok} />}
        {i.proposal ? <Run p={i.proposal} /> : !!i.note.trim() && <Markdown text={i.note} />}
        <Thumbs ids={(i.images ?? []).filter((x) => x.mime.startsWith('image/')).map((x) => x.id)} width={84} />
        <FileLinks files={(i.images ?? []).map((x) => (x.video ? { ...x.video, mime: 'video/mp4' } : x))} />
      </View>
    </View>
  );
}

function Verdict({ ok }: { ok: boolean }) {
  const theme = useTheme();
  const Icon = ok ? Check : Undo2;
  return (
    <View style={s.verdict} accessibilityLiveRegion="polite">
      <Icon size={18} color={ok ? theme.ok : theme.muted} />
      <Txt kind="head">{verdictWord(ok)}</Txt>
    </View>
  );
}

function Run({ p }: { p: NonNullable<ThreadItem['proposal']> }) {
  const end = runOutcome(p);
  return (
    <View style={s.run}>
      <Command text={runCommand(p)} secrets={p.run?.secrets} />
      {end ? (
        <Txt kind="sub" tone="muted">
          {[end.word, end.why].filter(Boolean).join(' · ')}
        </Txt>
      ) : (
        <ProposalBar id={p.id} worktrees={{}} flush />
      )}
    </View>
  );
}

const s = StyleSheet.create({
  shrink: { flexShrink: 1 },
  face: { alignSelf: 'flex-start' },
  mark: { width: 28, height: 28, borderRadius: 14, alignItems: 'center', justifyContent: 'center' },
  by: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  asks: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  verdict: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  run: { gap: 8 },
});
