// The Mac release workflow publishes a channel index and keeps the update files with each version's release.
import { UPDATE_CHANNELS, type UpdateChannel } from '@handline/app-core/shared';

export type { UpdateChannel };

export const isChannel = (v: unknown): v is UpdateChannel => UPDATE_CHANNELS.includes(v as UpdateChannel);

/** The update file of a channel's release for one architecture: Stable keeps electron-builder's `latest` name. */
export const ymlFile = (channel: UpdateChannel, arch: 'arm64' | 'x64'): string =>
  `${channel === 'stable' ? 'latest' : channel}${arch === 'x64' ? '-x64' : ''}-mac.yml`;

const downloadBase = (repo: string, tag: string): string => `https://github.com/${repo}/releases/download/${tag}`;
const versionPattern = /^\d+\.\d+\.\d+$/;

/** The channel's download address, or null when the published index has no release for that channel. */
export async function findRelease(o: {
  repo: string;
  channel: UpdateChannel;
  json: (url: string) => Promise<unknown>;
}): Promise<string | null> {
  const index = await o.json(`https://raw.githubusercontent.com/${o.repo}/mac-release-index/channels.json`);
  if (!index || typeof index !== 'object' || Array.isArray(index)) throw new Error('the Mac release index is invalid');
  const version = (index as Partial<Record<UpdateChannel, unknown>>)[o.channel];
  if (version === undefined) return null;
  if (typeof version !== 'string' || !versionPattern.test(version)) throw new Error('the Mac release index is invalid');
  return downloadBase(o.repo, `v${version}`);
}

/** The page of one version's release. */
export const versionPage = (repo: string, version: string): string => `https://github.com/${repo}/releases/tag/v${version}`;

/** The release of one version (tag v<version>) and the update file it holds for this architecture, of whichever channel it was
 * built for; null when there is no such release or it holds none. */
export async function findVersion(o: {
  repo: string;
  version: string;
  arch: 'arm64' | 'x64';
  exists: (url: string) => Promise<boolean>;
}): Promise<{ base: string; file: string } | null> {
  if (!versionPattern.test(o.version)) return null;
  const base = downloadBase(o.repo, `v${o.version}`);
  const files = UPDATE_CHANNELS.map((channel) => ymlFile(channel, o.arch));
  const checks = await Promise.allSettled(files.map((file) => o.exists(`${base}/${file}`)));
  const file = files.find((_, index) => checks[index]?.status === 'fulfilled' && checks[index].value);
  if (file) return { base, file };
  const failed = checks.find((check) => check.status === 'rejected');
  if (failed) throw failed.reason;
  return null;
}
