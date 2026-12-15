// The three release channels of the Mac app (.github/workflows/mac-release.yml): every build is its own GitHub release, and a channel's newest
// is found through the GitHub API. A build's own channel is baked into its package.json; the person can pick another one in Settings.
import { UPDATE_CHANNELS, type UpdateChannel } from '@handline/app-core/shared';

export type { UpdateChannel };

export const isChannel = (v: unknown): v is UpdateChannel => UPDATE_CHANNELS.includes(v as UpdateChannel);

/** The update file of a channel's release for one architecture: Stable keeps electron-builder's `latest` name. */
export const ymlFile = (channel: UpdateChannel, arch: 'arm64' | 'x64'): string =>
  `${channel === 'stable' ? 'latest' : channel}${arch === 'x64' ? '-x64' : ''}-mac.yml`;

type Release = { tag_name?: unknown; draft?: unknown; assets?: { name?: unknown }[] };

const PAGES = 10;

/** The download address of the channel's newest release (…/releases/download/<tag>), null when it has none. Stable is the release marked
 * Latest; Canary and Nightly are the first non-draft release, newest first, holding the channel's yml for this architecture. */
export async function findRelease(o: {
  repo: string;
  channel: UpdateChannel;
  arch: 'arm64' | 'x64';
  json: (url: string) => Promise<unknown>;
}): Promise<string | null> {
  const api = `https://api.github.com/repos/${o.repo}/releases`;
  const at = (tag: unknown) => (typeof tag === 'string' && tag ? `https://github.com/${o.repo}/releases/download/${tag}` : null);
  if (o.channel === 'stable') return at(((await o.json(`${api}/latest`)) as Release | null)?.tag_name);
  const file = ymlFile(o.channel, o.arch);
  for (let page = 1; page <= PAGES; page++) {
    const list = (await o.json(`${api}?per_page=100&page=${page}`)) as Release[];
    if (!Array.isArray(list) || list.length === 0) return null;
    const hit = list.find((r) => r.draft !== true && r.assets?.some((a) => a.name === file));
    if (hit) return at(hit.tag_name);
  }
  return null;
}

/** The page of one version's release. */
export const versionPage = (repo: string, version: string): string => `https://github.com/${repo}/releases/tag/v${version}`;

/** The release of one version (tag v<version>) and the update file it holds for this architecture, of whichever channel it was
 * built for; null when there is no such release or it holds none. */
export async function findVersion(o: {
  repo: string;
  version: string;
  arch: 'arm64' | 'x64';
  json: (url: string) => Promise<unknown>;
}): Promise<{ base: string; file: string } | null> {
  const tag = `v${o.version}`;
  const r = (await o.json(`https://api.github.com/repos/${o.repo}/releases/tags/${encodeURIComponent(tag)}`)) as Release | null;
  if (!r || r.draft === true) return null;
  const names = new Set(r.assets?.map((a) => a.name));
  const file = UPDATE_CHANNELS.map((c) => ymlFile(c, o.arch)).find((f) => names.has(f));
  return file ? { base: `https://github.com/${o.repo}/releases/download/${tag}`, file } : null;
}
