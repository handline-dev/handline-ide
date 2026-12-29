// A branch's pull request as a chip: what holds it, its number on hover or beside it, a link to its page. And the tones every line about a pull request
// is drawn in, shared with the task's card.
import { pullChip, pullUnavailableText, type PullTone } from '@handline/app-core/shared';
import type { PullUnavailable, WorktreePR } from '@handline/client';
import { GitPullRequest } from 'lucide-react';
import { useMasterName } from '#src/connection/master.tsx';

// @sort-keys
export const PULL_TONE: Record<PullTone, string> = {
  bad: 'text-danger',
  good: 'text-success',
  quiet: 'text-muted',
  wait: 'text-warning-text',
};

/** The pull request of a branch (worktrees.list's `pr`): what holds it, `2 checks failing`, its number on hover, or
 *  `numbered` before it. A click opens it on GitHub. */
export function PullChip({ pr, numbered = false }: { pr: WorktreePR; numbered?: boolean }) {
  const line = pullChip(pr);
  return (
    <a
      href={pr.url}
      target="_blank"
      rel="noreferrer"
      title={`#${pr.number} · ${line.text}`}
      className="-mx-1 flex h-5 min-w-0 flex-wrap content-start items-center gap-x-1 overflow-hidden rounded-md px-1 py-0.5 text-xs outline-none hover:bg-hover/30 focus-visible:ring-2 focus-visible:ring-accent"
    >
      <GitPullRequest size={13} className={`h-4 shrink-0 ${PULL_TONE[line.tone]}`} />
      <span className={numbered ? 'shrink-0 text-fg tabular-nums' : 'sr-only'}>#{pr.number}</span>
      {/* In a narrow row the words leave whole, wrapping out of sight, rather than being cut; the mark keeps their tone. */}
      <span className={`whitespace-nowrap ${PULL_TONE[line.tone]}`}>{line.text.charAt(0).toUpperCase() + line.text.slice(1)}</span>
    </a>
  );
}

/** Why no branch shows a pull request, when it is the daemon's gh that cannot be used; nothing when it can. */
export function PullsUnavailable({ why, className = '' }: { why?: PullUnavailable | null; className?: string }) {
  const host = useMasterName().name || undefined;
  if (!why) return null;
  return <p className={`text-xs text-muted ${className}`}>{pullUnavailableText(why, { what: 'Pull requests are not shown', host })}</p>;
}
