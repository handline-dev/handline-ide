// A change or a command an agent asks the person to allow, and its answers.
import { Check, Play, X } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { changeRows, decidedTitle, refusedStep, stepRows, type StepIn } from '@handline/app-core/requests';
import { commandSteps, plainRefs, textDiff } from '@handline/app-core/shared';
import { useDirectory, useNameOf, useProposalAnswer } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { Button } from '#src/ui/Button.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { notice } from '#src/ui/toasts.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type Worktrees = Record<string, 'save' | 'force'>;
const WORKTREE = { save: 'Keep work', force: 'Delete work' } as const;

/** What each retire step's worktree becomes unless the person picks the other. */
export const firstWorktrees = (p: Proposal | undefined): Worktrees =>
  Object.fromEntries((p?.changes ?? []).flatMap((c) => (c.worktree?.[0] ? [[c.agent, c.worktree[0]]] : [])));

export function ProposalAsk({ p, worktrees, pick }: { p: Proposal; worktrees: Worktrees; pick: (w: Worktrees) => void }) {
  const nameOf = useNameOf();
  const dir = useDirectory();
  const steps: StepIn[] = p.changes?.length ? p.changes : [{ kind: p.kind ?? '', agent: p.agent, diff: p.diff }];
  const refused = refusedStep(p.error, steps.length);
  return (
    <View style={s.ask}>
      <Txt kind="title">{decidedTitle(p, nameOf, (t) => plainRefs(dir, t))}</Txt>
      {p.reason && <Markdown text={p.reason} />}
      {p.run ? (
        <Command text={p.run.command} folder={p.run.cwd} />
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

export function Command({ text, folder }: { text: string; folder?: string }) {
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
    </View>
  );
}

function Step(p: { step: StepIn; worktree?: 'save' | 'force'; pick: (w: Worktrees) => void; all: Worktrees }) {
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
              onPress={() => pick({ ...all, [step.agent]: w })}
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

/** Deny, and Allow or Run. `answered` runs at the press; a refusal is said, and the row is in the list again. `flush`: inside content that
 *  has its own margins. */
export function ProposalBar(p: { id: number; worktrees: Worktrees; answered?: () => void; flush?: boolean }) {
  const { id, worktrees, answered, flush = false } = p;
  const { listed, asked, changed, answer } = useProposalAnswer(id);
  const [pressed, setPressed] = useState<'approve' | 'reject' | null>(null);
  const run = listed?.kind === 'run';
  const press = async (decision: 'approve' | 'reject') => {
    setPressed(decision);
    const going = answer(decision, worktrees);
    answered?.();
    const r = await going;
    setPressed(null);
    if (r.end === 'changed') notice('Proposal changed · open it first');
    else if (r.end === 'refused' && r.said) notice(r.said);
  };
  const busy = asked ?? pressed;
  return (
    <View style={[s.bar, flush && s.flush]}>
      <Button label="Deny" icon={X} busy={busy === 'reject'} disabled={!!busy} onPress={() => void press('reject')} style={s.fill} />
      <Button
        label={run ? 'Run' : 'Allow'}
        icon={run ? Play : Check}
        tone="primary"
        busy={busy === 'approve'}
        disabled={!!busy || !listed || changed}
        onPress={() => void press('approve')}
        style={s.fill}
      />
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  ask: { gap: 14 },
  step: { gap: 4 },
  command: { gap: 6 },
  code: { borderRadius: 10 },
  codeIn: { padding: 12 },
  mono: { fontFamily: 'Menlo', fontSize: 13, lineHeight: 19 },
  choices: { gap: 4, paddingTop: 4 },
  choice: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 36 },
  noMark: { width: 18 },
  bar: { flexDirection: 'row', gap: 10, paddingHorizontal: 16, paddingVertical: 10 },
  flush: { paddingHorizontal: 0, paddingVertical: 0 },
});
