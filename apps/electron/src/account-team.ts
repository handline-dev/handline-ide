export const isAccountTeamId = (id: string): boolean => id.length === 36 && /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(id);

/** A team link only selects a team and gives its display name. */
export function accountTeamLink(link: string): { id: string; name: string } | null {
  if (link.length > 2048) return null;
  const parts = /^handline:\/\/team\/(?<id>[^/?#]+)(?:#(?<fragment>[^\r\n]*))?$/.exec(link)?.groups;
  if (!parts?.id || !isAccountTeamId(parts.id)) return null;
  return { id: parts.id, name: (new URLSearchParams(parts.fragment).get('name') ?? '').slice(0, 200) };
}
