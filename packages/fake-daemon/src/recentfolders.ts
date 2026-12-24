// The git folders repos.recent offers a new workspace: where the person ran Claude Code and Codex lately, then ones found by a scan.
import type { RecentFolder, RepoChat } from '@handline/contract';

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

/** The Claude Code chats repos.chats lists for a folder, newest first. Only a folder here has any. */
export const CHATS: Record<string, RepoChat[]> = {
  '/Users/me/code/shop-api': [
    { id: 'c0a1', title: 'Fix the checkout total', branch: 'fix/checkout-total', last_at: '2026-11-17T08:40:00Z', carry: true },
    { id: 'c0a2', title: null, branch: 'main', last_at: '2026-11-15T14:02:00Z', carry: true },
    { id: 'c0a3', title: 'Orders export', branch: 'orders-export', last_at: '2026-09-30T10:00:00Z', carry: false },
  ],
  '/Users/me/code/shop-web': [{ id: 'c0b1', title: 'Cart page', branch: 'cart', last_at: '2026-11-16T18:05:00Z', carry: true }],
};

/** The person's own Claude Code and Codex chats chats.list gives for a folder, newest first. */
export const OWN_CHATS: Record<
  string,
  { id: string; tool: 'claude' | 'codex'; folder: string; title: string; last: string; messages: number; branch?: string }[]
> = {
  '/fake/site': [
    {
      id: 's1',
      tool: 'claude',
      folder: '/fake/site',
      title: 'Fix the sign-in redirect loop',
      last: '2026-12-24T09:00:00Z',
      messages: 84,
      branch: 'fix-signin',
    },
    {
      id: 's2',
      tool: 'claude',
      folder: '/fake/site',
      title: 'Docs: rewrite the install guide',
      last: '2026-12-23T11:00:00Z',
      messages: 31,
      branch: 'main',
    },
    {
      id: 's3',
      tool: 'codex',
      folder: '/fake/site',
      title: 'Add dark mode to the docs site',
      last: '2026-12-22T11:00:00Z',
      messages: 12,
      branch: 'dark-docs',
    },
    {
      id: 's4',
      tool: 'claude',
      folder: '/fake/site',
      title: 'Search box for the guides',
      last: '2026-12-20T11:00:00Z',
      messages: 57,
      branch: 'search',
    },
  ],
};
