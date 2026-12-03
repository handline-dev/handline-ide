// At the end of a chat whose agent asked the founder for something (a proposal: change a file or a setting): what it
// asks, why, exactly what changes (the command, each change's lines, a file's text before and after), and Deny or Run here, the same
// answers its Requests row gives.
import { Refs } from '#src/ui/refs.tsx';
import { groupSameChange, plainRefs, proposalTitle } from '@handline/app-core';
import { useDirectory, useNameOf, useProposals, useRead } from '@handline/app-data';
import type { PendingRequest, Proposal } from '@handline/client';
import { GroupAnswers, GroupRows, useLeftOut } from '#src/chat/ProposalGroup.tsx';
import { Lightbulb } from 'lucide-react';
import { ChangeRows } from '#src/requests/ChangeRows.tsx';
import { CommandText } from '#src/ui/CommandText.tsx';
import { TextDiff } from '#src/requests/ProposalView.tsx';
import { TurnQuick } from '#src/requests/TurnQuick.tsx';

export function ProposalCards({ agent }: { agent: string }) {
  const listed = useProposals().data?.proposals ?? [];
  const asked = (id: string) => listed.find((x) => String(x.id) === id && x.requested_by === agent);
  const turns = useRead('requests.pending', {}).data?.answer.filter((x) => x.source === 'proposal' && x.id && asked(x.id)) ?? [];
  const nameOf = useNameOf();
  // A command to run is drawn where it was asked, among the chat's lines (Rows).
  const { left, toggle } = useLeftOut();
  const shown = turns.map((t) => ({ t, p: asked(t.id!)! })).filter((x) => x.p.kind !== 'run');
  const groups = groupSameChange(shown.map((x) => ({ ...x.p, turn: x.t }))).map((g) => g.sort((a, b) => a.id - b.id));
  // Oldest first and keyed by it, so one more joining grows in at the bottom of the same card.
  return (
    <>
      {groups.map((g) => (
        <Card
          key={g[0].id}
          group={g}
          left={left}
          toggle={toggle}
          title={proposalTitle(
            g.length > 1 ? { ...g[0], kind: 'bundle', changes: g.map((x) => ({ kind: 'settings', agent: x.agent })) } : g[0],
            nameOf,
          )}
        />
      ))}
    </>
  );
}

type CardProps = { group: (Proposal & { turn: PendingRequest })[]; title: string; left: Set<number>; toggle: (id: number) => void };

// The boxes left out live above the cards, by proposal, so a card rebuilt when its oldest leaves keeps them.
function Card({ group, title, left, toggle }: CardProps) {
  const p = group[0];
  return (
    <div data-proposal={p.id} className="my-2 flex flex-col gap-3 rounded-lg border border-border p-3 text-sm">
      <div className="flex gap-2.5">
        <Lightbulb size={16} className="mt-0.5 shrink-0 text-warning" />
        <div className="flex min-w-0 flex-col gap-0.5">
          <p className="font-medium text-fg">{title}</p>
          {p.reason && (
            <p className="text-muted">
              <Refs text={p.reason} />
            </p>
          )}
        </div>
      </div>
      {group.length > 1 ? <GroupRows group={group} left={left} toggle={toggle} /> : <Changes p={p} />}
      <div className="flex justify-end gap-2 max-sm:*:flex-1">
        {group.length > 1 ? <GroupAnswers group={group} left={left} /> : <TurnQuick p={p.turn} />}
      </div>
    </div>
  );
}

/** Each change a yes makes, full width: a file's text before and after, any other its own lines. */
function Changes({ p }: { p: Proposal }) {
  const nameOf = useNameOf();
  const dir = useDirectory();
  const steps = p.changes?.length ? p.changes : [{ kind: p.kind ?? '', agent: p.agent, diff: p.diff }];
  return (
    <div className="flex flex-col gap-2">
      {steps.map((c, i) =>
        c.after != null ? (
          <div key={i} className="flex flex-col gap-1">
            <p className="text-xs text-muted">
              {nameOf(c.agent)}'s {c.file}: removed lines in red, added in green
            </p>
            <TextDiff before={c.before ?? ''} after={c.after} />
          </div>
        ) : c.kind === 'run' ? (
          // The command as it will run, whole, and the folder it runs in; the words of the change when the daemon sends no run.
          <CommandText
            key={i}
            text={
              p.run?.command ??
              plainRefs(dir, c.diff)
                .split('\n')
                .filter((l) => l.trim())
                .join('\n')
            }
            folder={p.run?.cwd}
          />
        ) : (
          <ChangeRows key={i} diff={plainRefs(dir, c.diff)} kind={c.kind} place={c.kind === 'rules' ? c.agent : undefined} />
        ),
      )}
    </div>
  );
}
