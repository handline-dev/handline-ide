// The git folders repos.recent offers a new workspace: where the person ran Claude Code and Codex lately, then ones found by a scan.
import type { RecentFolder } from '@handline/contract';

/** Session folders first (most sessions first, 3 or more picked), then scanned ones with none, as the daemon orders them. */
export const RECENT: RecentFolder[] = [
  {
    path: '/Users/me/code/shop-api',
    name: 'shop-api',
    touched_at: '2026-11-17T08:40:00Z',
    sessions_30d: 23,
    picked: true,
    setup: { script: 'pnpm install', copy: ['.env'], saved: false },
  },
  {
    path: '/Users/me/code/shop-web',
    name: 'shop-web',
    touched_at: '2026-11-16T18:05:00Z',
    sessions_30d: 11,
    picked: true,
    setup: { script: 'pnpm install', copy: ['.env.local'], saved: false },
  },
  {
    path: '/Users/me/code/infra',
    name: 'infra',
    touched_at: '2026-11-12T10:20:00Z',
    sessions_30d: 4,
    picked: true,
    setup: { script: '', copy: ['.env'], saved: false },
  },
  {
    path: '/Users/me/code/garden',
    name: 'garden',
    touched_at: '2026-11-06T09:12:00Z',
    sessions_30d: 0,
    picked: false,
    setup: { script: 'pnpm install', copy: ['.env'], saved: false },
  },
  {
    path: '/Users/me/side/notes-app',
    name: 'notes-app',
    touched_at: '2026-10-28T17:40:00Z',
    sessions_30d: 0,
    picked: false,
    setup: { script: '', copy: [], saved: false },
  },
];
