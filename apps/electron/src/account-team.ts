export const isAccountTeamId = (id: string): boolean => id.length === 36 && /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(id);

/** A team link selects a team, gives its display name, and may carry a one-time sign-in code (the page's Open Handline). */
export function accountTeamLink(link: string): { id: string; name: string; code?: string } | null {
  if (link.length > 2048) return null;
  const parts = /^handline:\/\/team\/(?<id>[^/?#]+)(?:#(?<fragment>[^\r\n]*))?$/.exec(link)?.groups;
  if (!parts?.id || !isAccountTeamId(parts.id)) return null;
  const fragment = new URLSearchParams(parts.fragment);
  const code = fragment.get('code') ?? '';
  return { id: parts.id, name: (fragment.get('name') ?? '').slice(0, 200), ...(/^[A-Za-z0-9_-]{16,256}$/.test(code) ? { code } : {}) };
}
