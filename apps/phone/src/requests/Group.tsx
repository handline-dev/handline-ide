// Proposals of one kind waiting together: one screen to pick which to allow, and one answer for them all.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Check, Circle, CircleCheck, X } from 'lucide-react-native';
import { useState, type ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { askerName, changeRows, foldTurn, GROUP_LABEL, turnKey } from '@handline/app-core/requests';
import { agoOrDate, plainRefs } from '@handline/app-core/shared';
import {
  classify,
  sentence,
  settledOf,
  useAnyUnread,
  useDirectory,
  useNameOf,
  usePending,
  useProposals,
  useRequests,
  useWrite,
  grantOf,
} from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { RequestsViewRow } from '@handline/client';
import { RequestItem } from '#src/requests/Item.tsx';
import { EndedBar } from '#src/requests/EndedBar.tsx';
import { ItemShape, requestLayout } from '#src/requests/Shapes.tsx';
import { StoppedGroup } from '#src/requests/Stopped.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Face } from '#src/ui/Face.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { NameTxt } from '#src/ui/NameTxt.tsx';
import { NoteBox } from '#src/ui/NoteBox.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { notice } from '#src/ui/toasts.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Decision = 'approve' | 'reject';
/** `settled`: it had ended already elsewhere, and this is what the daemon said of it. */
type End = { ok: true; settled?: string } | { ok: false; why: string };
type Ended = { decision: Decision; ends: Map<string, End> };

/** The proposals of `kind` waiting now, as the list folds them. */
export function useGroupRows(kind: string): RequestsViewRow[] {
  const { turn } = useRequests();
  const f = foldTurn(turn.map((p) => ({ p, cluster: '' }))).find((x) => 'kind' in x && x.kind === kind);
  return f && 'rows' in f ? f.rows.map((x) => x.p) : [];
}

export function Group({ route }: StaticScreenProps<{ kind: string }>) {
  const { loaded, failed, retry, turn } = useRequests();
  const { kind } = route.params;
  // The last one left is still listed there, though the list folds two or more.
  if (loaded) return kind === 'restart' ? <StoppedGroup kind={kind} live={turn.filter((p) => p.stopped_agent)} /> : <Loaded kind={kind} />;
  return (
    <Screen>
      <Waiting failed={failed} retry={() => void retry()}>
        <ItemShape proposal={false} />
      </Waiting>
    </Screen>
  );
}

function Loaded({ kind }: { kind: string }) {
  const live = useGroupRows(kind);
  const [opened] = useState(() => new Set(live.flatMap((p) => (p.id ? [p.id] : []))));
  // Answered here or elsewhere, a row leaves the list: the screen keeps what it showed, to say how each ended.
  const [seen, setSeen] = useState<Map<string, RequestsViewRow>>(() => new Map());
  if (live.some((p) => p.id && seen.get(p.id) !== p))
    setSeen(new Map([...seen, ...live.flatMap((p): [string, RequestsViewRow][] => (p.id ? [[p.id, p]] : []))]));
  const [ended, setEnded] = useState<Ended | null>(null);
  const ends = ended?.ends ?? null;
  if (!ends && live.length === 1 && live[0]) return <RequestItem row={turnKey(live[0])} />;
  if (!ends && !live.length)
    return (
      <Screen>
        <Txt tone="muted" style={s.none}>
          Already answered
        </Txt>
      </Screen>
    );
  const members = ends ? [...seen.values()] : live;
  return <Body kind={kind} members={members} opened={opened} ended={ended} done={setEnded} />;
}

function Body(a: { kind: string; members: RequestsViewRow[]; opened: ReadonlySet<string>; ended: Ended | null; done: (e: Ended) => void }) {
  const { kind, members, opened, ended, done } = a;
  const ends = ended?.ends ?? null;
  const nav = useNavigation();
  const now = useNow();
  const nameOf = useNameOf();
  const [first] = members;
  const [on, setOn] = useState<ReadonlySet<string>>(() => new Set(opened));
  const ticked = (p: RequestsViewRow) => on.has(p.id ?? '');
  const flip = (p: RequestsViewRow) =>
    setOn((x) => {
      const n = new Set(x);
      if (!n.delete(p.id ?? '')) n.add(p.id ?? '');
      return n;
    });
  const picked = members.filter(ticked);
  const unread = useAnyUnread(members.map((p) => Number(p.id)));
  const decide = useWrite('proposal.decide', undefined, { inline: true }); // each row says its own refusal
  const listed = useProposals().data?.proposals;
  const busy = usePending('proposal.decide').some((w) => members.some((p) => Number(p.id) === w.proposal));
  const [held, setHeld] = useState<{ decision: Decision; subjects: Map<string, string | undefined> } | null>(null);
  const subjectOf = (p: RequestsViewRow) => listed?.find((x) => String(x.id) === p.id)?.subject ?? p.proposal?.subject;
  const answer = async (decision: Decision, note?: string, subjects?: Map<string, string | undefined>) => {
    setHeld(null);
    const on = decision === 'approve' ? picked : members;
    const out = new Map<string, End>();
    await Promise.all(
      on.map(async (p) => {
        const id = p.id ?? '';
        try {
          await decide.mutateAsync({
            proposal: Number(id),
            decision,
            ...(decision === 'approve' ? { subject: subjects ? subjects.get(id) : subjectOf(p) } : {}),
            ...(decision === 'approve' ? grantOf(p.proposal) : {}),
            ...(note && { note }),
          });
          out.set(id, { ok: true });
        } catch (e) {
          const already = settledOf(e);
          out.set(id, already ? { ok: true, settled: already.reason } : { ok: false, why: sentence(classify(e)) || 'Try again' });
        }
      }),
    );
    const bad = [...out.values()].filter((x) => !x.ok).length;
    if (bad) notice(`${bad} of ${on.length} not ${decision === 'approve' ? 'allowed' : 'denied'}`);
    done({ decision, ends: out });
  };
  const run = kind === 'run';
  const allowWord = run ? 'Run' : 'Allow';
  const writing = held && (held.decision === 'reject' || !unread) ? held : null;
  let bar: ReactNode;
  if (ended) {
    const results = [...ended.ends.values()];
    const already = results.filter((x) => x.ok && x.settled).length;
    const ok = results.filter((x) => x.ok).length - already;
    const word = ended.decision === 'reject' ? 'denied' : run ? 'run' : 'allowed';
    bar = (
      <EndedBar
        icon={ended.decision === 'reject' ? X : Check}
        ok={ok > 0 && ended.decision === 'approve'}
        said={[ok || !already ? `${ok} ${word}` : '', already ? `${already} already answered` : ''].filter(Boolean).join(' · ')}
      />
    );
  } else if (writing) {
    const approve = writing.decision === 'approve';
    bar = (
      <NoteBox
        box={`${writing.decision}:group:${kind}`}
        head={`${approve ? allowWord : 'Deny'} with a note`}
        hint="Anything to add"
        kept={undefined}
        label={approve ? allowWord : 'Deny all'}
        icon={approve ? Check : X}
        send={(words) => void answer(writing.decision, words, writing.subjects)}
        close={() => setHeld(null)}
        mayBeEmpty
        withPictures={false}
        flush={false}
      />
    );
  } else {
    const hold = (decision: Decision) => () => setHeld({ decision, subjects: new Map(members.map((p) => [p.id ?? '', subjectOf(p)])) });
    bar = (
      <View style={s.bar}>
        <Button
          label="Deny all"
          icon={X}
          busy={busy}
          disabled={busy}
          onPress={() => void answer('reject')}
          onHold={hold('reject')}
          style={s.fill}
        />
        <Button
          label={`${allowWord} ${picked.length}`}
          icon={Check}
          tone="primary"
          busy={busy}
          disabled={busy || unread || !picked.length}
          onPress={() => void answer('approve')}
          onHold={hold('approve')}
          style={s.fill}
        />
      </View>
    );
  }
  const asker = first ? askerName(first, { proposal: first.proposal, nameOf }) : '';
  const who = first?.proposal?.requested_by ?? first?.agent;
  return (
    <Screen bar={bar}>
      <ScrollView contentContainerStyle={[requestLayout.page, s.body]}>
        <View style={s.head}>
          <Txt kind="title">
            {GROUP_LABEL[kind] ?? kind} <Txt tone="muted">{members.length}</Txt>
          </Txt>
          <Pressable style={s.who} disabled={!who} onPress={who ? () => nav.navigate('Chat', { agent: who }) : undefined}>
            {who && <Face who={who} size={20} />}
            <NameTxt width={128} tone="muted">{`${asker}${first ? ` · ${agoOrDate(first.last_at, now)}` : ''}`}</NameTxt>
          </Pressable>
        </View>
        {first?.proposal?.reason && <Markdown text={first.proposal.reason} />}
        <View>
          {members.map((p) => (
            <Line
              key={p.id}
              p={p}
              on={ticked(p)}
              fresh={!opened.has(p.id ?? '')}
              end={ends?.get(p.id ?? '')}
              flip={ends ? undefined : () => flip(p)}
            />
          ))}
        </View>
      </ScrollView>
    </Screen>
  );
}

function Line({ p, on, fresh, end, flip }: { p: RequestsViewRow; on: boolean; fresh: boolean; end?: End; flip?: () => void }) {
  const theme = useTheme();
  const dir = useDirectory();
  const nameOf = useNameOf();
  const grey = !on && !end;
  let lead = on ? <CircleCheck size={22} color={theme.link} /> : <Circle size={22} color={theme.muted} />;
  if (end) lead = end.ok ? <Check size={20} color={end.settled ? theme.muted : theme.ok} /> : <X size={20} color={theme.block} />;
  const x = p.proposal;
  return (
    <Pressable
      accessibilityRole={flip ? 'checkbox' : undefined}
      accessibilityState={flip ? { checked: on } : undefined}
      disabled={!flip}
      onPress={flip}
      style={[requestLayout.pick, { borderColor: theme.line }]}
    >
      <View style={requestLayout.lead}>{lead}</View>
      <View style={requestLayout.words}>
        <View style={s.who}>
          <NameTxt width={104} bold={!grey} tone={grey ? 'muted' : undefined}>
            {nameOf(p.agent ?? '')}
          </NameTxt>
          {fresh && !end && (
            <Txt kind="meta" bold style={{ color: theme.link }}>
              New
            </Txt>
          )}
        </View>
        {x &&
          changeRows(plainRefs(dir, x.diff), x.kind).map((c, i) =>
            'text' in c ? (
              <Txt key={i} tone={grey ? 'muted' : undefined}>
                {c.text}
              </Txt>
            ) : (
              <Txt key={i} tone="muted">
                {`${c.what}  `}
                {c.from && <Txt tone="muted" style={s.old}>{`${c.from}`}</Txt>}
                {c.from && ' → '}
                <Txt tone={grey ? 'muted' : undefined} bold={!grey}>
                  {c.to}
                </Txt>
              </Txt>
            ),
          )}
        {end && !end.ok && (
          <Txt kind="sub" tone="block" bold>
            {`Not allowed · ${end.why}`}
          </Txt>
        )}
        {end?.ok && end.settled && (
          <Txt kind="sub" tone="muted">
            {end.settled}
          </Txt>
        )}
      </View>
    </Pressable>
  );
}

const s = StyleSheet.create({
  body: { paddingBottom: 24 },
  head: { gap: 2 },
  none: { textAlign: 'center', paddingVertical: 64 },
  bar: { flexDirection: 'row', gap: 10, paddingHorizontal: 16, paddingVertical: 10 },
  fill: { flex: 1 },
  who: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  old: { textDecorationLine: 'line-through' },
});
