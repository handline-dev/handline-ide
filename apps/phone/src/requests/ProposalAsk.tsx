// A change or a command an agent asks the person to allow, and its answers.
import { Check, KeyRound, Pin, Play, TriangleAlert, X } from 'lucide-react-native';
import { useState, type ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { changeRows, decidedTitle, hangRow, refusedStep, stepRows, type StepIn } from '@handline/app-core/requests';
import { commandSteps, plainRefs, textDiff } from '@handline/app-core/shared';
import { useDirectory, useNameOf, useProposalAnswer } from '@handline/app-data';
import type { HangPlace, Proposal } from '@handline/client';
import { Button } from '#src/ui/Button.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { Pager } from '#src/ui/Pictures.tsx';
import { NoteBox } from '#src/ui/NoteBox.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { notice } from '#src/ui/toasts.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type Worktrees = Record<string, 'save' | 'force'>;
const WORKTREE = { save: 'Keep work', force: 'Delete work' } as const;

/** What each retire step's worktree becomes unless the person picks the other. */
export const firstWorktrees = (p: Proposal | undefined): Worktrees =>
  Object.fromEntries((p?.changes ?? []).flatMap((c) => (c.worktree?.[0] ? [[c.agent, c.worktree[0]]] : [])));

/** `pick`: none once it is answered. */
export function ProposalAsk({ p, worktrees, pick }: { p: Proposal; worktrees: Worktrees; pick?: (w: Worktrees) => void }) {
  const nameOf = useNameOf();
  const dir = useDirectory();
  const theme = useTheme();
  const steps: StepIn[] = p.changes?.length ? p.changes : [{ kind: p.kind ?? '', agent: p.agent, diff: p.diff }];
  const refused = refusedStep(p.error, steps.length);
  return (
    <View style={s.ask}>
      <View style={s.head}>
        {p.hang && <Pin size={18} color={theme.wait} />}
        <Txt kind="title" style={s.title}>
          {decidedTitle(p, nameOf, (t) => plainRefs(dir, t))}
        </Txt>
      </View>
      {p.reason && <Markdown text={p.reason} />}
      {p.run ? (
        <Command text={p.run.command} folder={p.run.cwd} secrets={p.run.secrets} />
      ) : p.hang ? (
        <Hang hang={p.hang} error={pick ? p.error : null} />
      ) : (
        stepRows(steps, nameOf).map((r, i) => (
          <View key={i} style={s.step}>
            {'names' in r ? (
              <Txt>{r.names.join(', ')}</Txt>
            ) : (
              <Step step={r.step} worktree={worktrees[r.step.agent]} pick={pick} all={worktrees} />
            )}
            {refused && r.at.includes(refused.at) && (
              <Txt kind="sub" tone="block">
                {refused.why}
              </Txt>
            )}
          </View>
        ))
      )}
      {p.run?.risks.map((risk) => (
        <Txt key={risk} kind="sub" tone="wait">
          {risk}
        </Txt>
      ))}
    </View>
  );
}

function Hang({ hang, error }: { hang: NonNullable<Proposal['hang']>; error?: string | null }) {
  const { what, to, title, noPlace, moved, refused } = hangRow(hang, error);
  const lost = (hang.kind === 'picture' || hang.kind === 'file') && !hang.file;
  return (
    <>
      <Line what={what}>
        {to}
        {lost && <Txt tone="muted"> · Not kept</Txt>}
      </Line>
      {title && <Line what="Title">{title}</Line>}
      {hang.place && (
        <Line what="Where">
          {hang.where}
          {moved && (
            <>
              <Txt tone="muted"> · </Txt>
              <Warn>{'Place\u00a0changed'}</Warn>
            </>
          )}
        </Line>
      )}
      {noPlace && (
        <Line what="Where">
          <Warn>{noPlace}</Warn>
        </Line>
      )}
      {hang.kind === 'picture' && hang.file && <Pager ids={[hang.file.id]} />}
      {refused && (
        <Txt kind="sub" tone="block">
          {refused}
        </Txt>
      )}
    </>
  );
}

function Warn({ children }: { children: string }) {
  const theme = useTheme();
  return (
    <Txt tone="wait">
      <TriangleAlert size={14} color={theme.wait} />
      {'\u00a0'}
      {children}
    </Txt>
  );
}

function Line({ what, children }: { what: string; children: ReactNode }) {
  return (
    <View style={s.line}>
      <Txt tone="muted" style={s.what}>
        {what}
      </Txt>
      <Txt style={s.fill}>{children}</Txt>
    </View>
  );
}

export function Command({ text, folder, secrets = [] }: { text: string; folder?: string; secrets?: string[] }) {
  const theme = useTheme();
  return (
    <View style={s.command}>
      <ScrollView horizontal style={[s.code, { backgroundColor: theme.codeBg }]} contentContainerStyle={s.codeIn}>
        <Text selectable style={[s.mono, { color: theme.codeInk }]}>
          {commandSteps(text)}
        </Text>
      </ScrollView>
      {folder && (
        <Txt kind="meta" tone="muted" numberOfLines={1} ellipsizeMode="head">
          {folder}
        </Txt>
      )}
      {secrets.length > 0 && (
        <View style={s.secrets}>
          <KeyRound size={14} color={theme.muted} />
          {secrets.map((name) => (
            <Text key={name} style={[s.chip, { borderColor: theme.line, color: theme.ink }]}>
              {name}
            </Text>
          ))}
        </View>
      )}
    </View>
  );
}

function Step(p: { step: StepIn; worktree?: 'save' | 'force'; pick?: (w: Worktrees) => void; all: Worktrees }) {
  const { step, worktree, pick, all } = p;
  const nameOf = useNameOf();
  const dir = useDirectory();
  const theme = useTheme();
  if (step.after != null)
    return (
      <>
        <Txt>{`${step.kind === 'rules' && step.agent === 'machine' ? 'This device' : nameOf(step.agent)} · ${step.file ?? ''}`}</Txt>
        {textDiff(step.before ?? '', step.after)
          .filter((l) => l.kind !== 'same')
          .map((l, i) => (
            <Txt key={i} kind="sub" style={{ backgroundColor: `${l.kind === 'add' ? theme.ok : theme.block}22` }}>
              {`${l.kind === 'add' ? '+' : '−'} ${l.text}`}
            </Txt>
          ))}
      </>
    );
  return (
    <>
      {changeRows(plainRefs(dir, step.diff), step.kind).map((c, i) =>
        'text' in c ? (
          <Txt key={i}>{c.text}</Txt>
        ) : (
          <Txt key={i}>
            <Txt tone="muted">{`${c.what}  `}</Txt>
            {c.from && <Txt tone="muted">{`${c.from} → `}</Txt>}
            {c.to}
          </Txt>
        ),
      )}
      {step.preflight && (
        <Txt kind="sub" tone="wait">
          {step.preflight}
        </Txt>
      )}
      {worktree && (step.worktree?.length ?? 0) > 1 && (
        <View style={s.choices}>
          {(['save', 'force'] as const).map((w) => (
            <Pressable
              key={w}
              accessibilityRole="radio"
              accessibilityState={{ checked: w === worktree }}
              disabled={!pick}
              onPress={() => pick?.({ ...all, [step.agent]: w })}
              style={s.choice}
            >
              {w === worktree ? <Check size={18} color={theme.link} /> : <View style={s.noMark} />}
              <Txt kind="sub">{WORKTREE[w]}</Txt>
            </Pressable>
          ))}
        </View>
      )}
    </>
  );
}

/** Deny, and Allow or Run, each held to add words; a refusal is said. `flush`: inside content that has its own margins. `place`: where the
 *  screen says a thing will hang. */
export function ProposalBar(b: { id: number; worktrees: Worktrees; flush?: boolean; place?: HangPlace }) {
  const { id, worktrees, flush = false, place } = b;
  const { listed, asked, changed, noPlace, answer, keptNote } = useProposalAnswer(id);
  const [pressed, setPressed] = useState<'approve' | 'reject' | null>(null);
  const [writing, setWriting] = useState<'approve' | 'reject' | null>(null);
  const run = listed?.kind === 'run';
  const allow = run ? { label: 'Run', icon: Play } : { label: 'Allow', icon: Check };
  const deny = { label: 'Deny', icon: X };
  const press = async (decision: 'approve' | 'reject', note?: string) => {
    setWriting(null);
    setPressed(decision);
    const r = await answer(decision, { worktrees, place, note });
    setPressed(null);
    if (r.end === 'changed') notice('Proposal changed · open it first');
    else if (r.end === 'refused' && r.said) notice(r.said);
  };
  const busy = asked ?? pressed;
  if (writing) {
    const { label, icon } = writing === 'approve' ? allow : deny;
    return (
      <NoteBox
        box={`${writing}:proposal:${id}`}
        head={`${label} with a note`}
        hint="Anything to add"
        label={label}
        icon={icon}
        kept={keptNote(writing)}
        send={(words) => void press(writing, words)}
        close={() => setWriting(null)}
        mayBeEmpty
        withPictures={false}
        flush={flush}
      />
    );
  }
  return (
    <View style={[s.bar, flush && s.flush]}>
      <Button
        {...deny}
        busy={busy === 'reject'}
        disabled={!!busy}
        onPress={() => void press('reject')}
        onHold={() => setWriting('reject')}
        style={s.fill}
      />
      <Button
        {...allow}
        tone="primary"
        busy={busy === 'approve'}
        disabled={!!busy || !listed || changed || noPlace}
        onPress={() => void press('approve')}
        onHold={() => setWriting('approve')}
        style={s.fill}
      />
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  ask: { gap: 14 },
  head: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  title: { flexShrink: 1 },
  line: { flexDirection: 'row', gap: 12 },
  what: { minWidth: 58 },
  step: { gap: 4 },
  command: { gap: 6 },
  code: { borderRadius: 10 },
  codeIn: { padding: 12 },
  mono: { fontFamily: 'Menlo', fontSize: 13, lineHeight: 19 },
  secrets: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 6 },
  chip: {
    fontFamily: 'Menlo',
    fontSize: 12,
    lineHeight: 16,
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 6,
    overflow: 'hidden',
  },
  choices: { gap: 4, paddingTop: 4 },
  choice: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 36 },
  noMark: { width: 18 },
  bar: { flexDirection: 'row', gap: 10, paddingHorizontal: 16, paddingVertical: 10 },
  flush: { paddingHorizontal: 0, paddingVertical: 0 },
});
