// A change or a command an agent asks the person to allow, and its answers.
import {
  ArrowRight,
  CalendarClock,
  Check,
  FileText,
  FolderPlus,
  Globe,
  KeyRound,
  Lightbulb,
  Package,
  Pencil,
  Pin,
  Play,
  ScrollText,
  Settings,
  Trash2,
  TriangleAlert,
  UserPlus,
  X,
  type LucideIcon,
} from 'lucide-react-native';
import { useState, type ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import { changeRows, hangRow, refusedStep, type StepRow } from '@handline/app-core/requests';
import { agoOrDate, commandSteps, plainRefs } from '@handline/app-core/shared';
import { useNow } from '@handline/app-react';
import { useDirectory, useNameOf, useProposalAnswer, useProposalText, useProposalWords } from '@handline/app-data';
import type { HangPlace, Proposal } from '@handline/client';
import { requestLayout } from '#src/requests/Shapes.tsx';
import { ChangeLoading, TextChange } from '#src/requests/TextChange.tsx';
import { Button, TextButton } from '#src/ui/Button.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { NameTxt } from '#src/ui/NameTxt.tsx';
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

const KIND_ICON: Record<string, LucideIcon> = {
  schedule: CalendarClock,
  settings: Settings,
  context: FileText,
  rules: ScrollText,
  sandbox: Globe,
  add: UserPlus,
  retire: Trash2,
  rename: Pencil,
  team: FolderPlus,
  secret: KeyRound,
  hang: Pin,
};

/** `pick`: none once it is answered. `note`: the person's words that went with the answer. */
export function ProposalAsk(a: { p: Proposal; worktrees: Worktrees; pick?: (w: Worktrees) => void; note?: string }) {
  const { p, worktrees, pick, note } = a;
  const words = useProposalWords();
  const dir = useDirectory();
  const theme = useTheme();
  const nameOf = useNameOf();
  const now = useNow();
  const asker = p.requested_by && p.requested_by !== 'human' ? p.requested_by : null;
  const Kind = (p.move ? Package : p.kind ? KIND_ICON[p.kind] : undefined) ?? Lightbulb;
  const { text, retry } = useProposalText(p);
  const refused = refusedStep(p.error, p.changes?.length || 1);
  return (
    <View style={s.ask}>
      <View style={requestLayout.proposal}>
        <View style={[requestLayout.tile, s.tile, { backgroundColor: theme.raised }]}>
          <Kind size={20} color={theme.wait} />
        </View>
        <View style={s.fill}>
          <Txt kind="title">{words.decided(p)}</Txt>
          <NameTxt known={!asker} width={128} kind="sub" tone="muted">
            {[asker && `${nameOf(asker)} asks`, agoOrDate(p.created, now)].filter(Boolean).join(' · ')}
          </NameTxt>
        </View>
      </View>
      {p.reason && (
        <View style={[s.quote, { borderLeftColor: theme.line }]}>
          <Markdown text={p.reason} />
        </View>
      )}
      {note && (
        <View style={s.step}>
          <Txt kind="sub" tone="muted">
            Note
          </Txt>
          <Txt>{plainRefs(dir, note)}</Txt>
        </View>
      )}
      {p.move ? (
        <MoveRows move={p.move} />
      ) : p.run ? (
        <Command text={p.run.command} folder={p.run.cwd} secrets={p.run.secrets} />
      ) : p.hang ? (
        <Hang hang={p.hang} error={pick ? p.error : null} />
      ) : text === 'reading' ? (
        <ChangeLoading />
      ) : text === 'failed' ? (
        <View style={s.failed}>
          <Txt tone="muted">Couldn't read the change</Txt>
          <TextButton label="Try again" onPress={retry} />
        </View>
      ) : (
        words.rows(p).map((r, i, all) => (
          <View key={i} style={s.step}>
            {'names' in r ? (
              <Txt>{r.names.join(', ')}</Txt>
            ) : r.text && r.step.after != null ? (
              <>
                {all.length === 1 && r.text.what === 'Rules' ? <Txt>{r.text.who}</Txt> : <Line what={r.text.what}>{r.text.who}</Line>}
                <TextChange before={r.step.before} after={r.step.after} waits={p.state === 'open'} />
              </>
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
              <Warn>{moved}</Warn>
            </>
          )}
        </Line>
      )}
      {noPlace && (
        <Line what="Where">
          <Warn>{noPlace.onPhone ?? noPlace.said}</Warn>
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

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** A move the agent asks for: where it goes, who pauses, what is sent, what is asked after. */
function MoveRows({ move }: { move: NonNullable<Proposal['move']> }) {
  return (
    <>
      <Line what="Moves">
        {`${move.from} → ${move.to}`}
        <Txt tone="muted">{`\n${move.workspace} · ${plural(move.folders, 'folder', 'folders')} · ${plural(move.worktrees, 'worktree', 'worktrees')}`}</Txt>
      </Line>
      <Line what="Meanwhile">
        {move.agents.length ? `${plural(move.agents.length, 'agent pauses', 'agents pause')} until the move ends` : 'No agent pauses'}
        {move.agents.length > 0 && <Txt tone="muted">{`\n${move.agents.join(', ')}`}</Txt>}
      </Line>
      <Line what="Sends">
        {'Only local changes: unpushed commits and uncommitted files' /* copy-ok: the agreed words */}
        <Txt tone="muted">{'\nThe rest comes from GitHub. Nothing is pushed there.' /* copy-ok: the agreed words */}</Txt>
      </Line>
      <Line what="Logins">{`Asked on ${move.to} when an agent starts there, if missing` /* copy-ok: the agreed words */}</Line>
    </>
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

function Step(p: {
  step: Extract<StepRow, { step: unknown }>['step'];
  worktree?: 'save' | 'force';
  pick?: (w: Worktrees) => void;
  all: Worktrees;
}) {
  const { step, worktree, pick, all } = p;
  const dir = useDirectory();
  const theme = useTheme();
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
export function ProposalBar(b: { id: number; kind?: Proposal['kind']; worktrees: Worktrees; flush?: boolean; place?: HangPlace }) {
  const { id, kind, worktrees, flush = false, place } = b;
  const { listed, asked, changed, noPlace, unread, reviewUnread, answer, keptNote } = useProposalAnswer(id, kind);
  const [typed, setTyped] = useState('');
  const theme = useTheme();
  const [pressed, setPressed] = useState<'approve' | 'reject' | null>(null);
  const [held, setHeld] = useState<{ decision: 'approve' | 'reject'; subject?: string } | null>(null);
  const run = listed?.kind === 'run';
  const moves = !!listed?.move;
  const allow = moves ? { label: 'Move', icon: ArrowRight } : run ? { label: 'Run', icon: Play } : { label: 'Allow', icon: Check };
  const deny = { label: moves ? "Don't move" : 'Deny', icon: X };
  const press = async (decision: 'approve' | 'reject', note?: string) => {
    setHeld(null);
    setPressed(decision);
    const r = await answer(decision, { worktrees, place, note: note ?? (typed.trim() || undefined) });
    setPressed(null);
    if (r.end === 'taken') setTyped('');
    if (r.end === 'changed') notice('Proposal changed · open it first');
    else if (r.end === 'refused' && r.said) notice(r.said);
  };
  const busy = asked ?? pressed;
  const cannotAllow = changed || noPlace || unread;
  // An Allow or a preferences answer is for the text shown when the button was held.
  const stale = cannotAllow || held?.subject !== listed?.subject;
  const needsSameText = held?.decision === 'approve' || (listed?.kind ?? kind) === 'preferences';
  const writing = reviewUnread || (needsSameText && stale) ? null : held?.decision;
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
        close={() => setHeld(null)}
        mayBeEmpty
        withPictures={false}
        flush={flush}
      />
    );
  }
  const buttons = (
    <View style={flush ? [s.bar, s.flush] : s.buttons}>
      <Button
        {...deny}
        busy={busy === 'reject'}
        disabled={!!busy || reviewUnread}
        onPress={() => void press('reject')}
        onHold={flush ? () => setHeld({ decision: 'reject', subject: listed?.subject }) : undefined}
        style={s.fill}
      />
      <Button
        {...allow}
        tone="primary"
        busy={busy === 'approve'}
        disabled={!!busy || !listed || cannotAllow}
        onPress={() => void press('approve')}
        onHold={flush ? () => setHeld({ decision: 'approve', subject: listed?.subject }) : undefined}
        style={s.fill}
      />
    </View>
  );
  if (flush) return buttons;
  return (
    <View style={s.stack}>
      <TextInput
        value={typed}
        onChangeText={setTyped}
        editable={!busy}
        placeholder="Add a note"
        placeholderTextColor={theme.muted}
        accessibilityLabel="Add a note"
        style={[s.note, { backgroundColor: theme.raised, color: theme.ink }]}
      />
      {buttons}
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  ask: { gap: 14 },
  tile: { alignItems: 'center', justifyContent: 'center' },
  quote: { borderLeftWidth: 2, paddingLeft: 14 },
  note: { minHeight: 44, borderRadius: 22, paddingHorizontal: 16, fontSize: 17 },
  stack: { gap: 10, paddingHorizontal: 16, paddingVertical: 10 },
  buttons: { flexDirection: 'row', gap: 10 },
  line: { flexDirection: 'row', gap: 12 },
  what: { minWidth: 58 },
  step: { gap: 4 },
  failed: { gap: 8, alignItems: 'flex-start' },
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
