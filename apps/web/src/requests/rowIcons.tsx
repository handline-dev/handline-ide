// The icon that says what kind of thing waits on the founder, and what a Requests row is about.
import type { PendingRequest } from '@handline/client';
import { isPersonKey } from '@handline/app-core/shared';
import type { HardDrive } from 'lucide-react';
import { AtSign, Lightbulb, ListChecks, MailWarning, MessageCircleQuestion, ShieldQuestion, Signpost, UserRound } from 'lucide-react';
import type { ReactNode } from 'react';
import { KindIcon } from '#src/requests/KindIcon.tsx';
import { WARN } from '#src/requests/warnings.ts';

// @sort-keys
const KIND: Record<PendingRequest['kind'], typeof HardDrive> = {
  allow: ShieldQuestion,
  ask: MessageCircleQuestion,
  decide: Signpost,
  warning: MailWarning,
};

/** What kind of thing waits on the founder, at a glance; the word in the grey line says it too. */
export function turnIcon(p: PendingRequest): ReactNode {
  if (p.warning) {
    const W = WARN[p.warning.kind];
    return <W size={16} className="text-warning-text" />;
  }
  const K = p.source === 'proposal' ? Lightbulb : KIND[p.kind];
  return <K size={16} className="text-muted" />;
}

/** In Requests, what a row is about: a task, an account, or the warning's own thing. */
export function subjectIcon(p: PendingRequest, kind?: string): ReactNode {
  // Asked by another person, by naming you.
  if (p.task !== null && p.kind !== 'warning' && isPersonKey(p.agent)) return <AtSign size={16} className="text-muted" />;
  if (p.task !== null) return <ListChecks size={16} className="text-muted" />;
  if (p.source === 'proposal') return <KindIcon kind={kind} />;
  if (p.warning?.kind === 'login') return <UserRound size={16} className="text-warning-text" />;
  return turnIcon(p);
}
