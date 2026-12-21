import { useEffect, useState } from 'react';

const repo = 'handline-dev/handline-ide';
export const releasesPage = `https://github.com/${repo}/releases`;
export const sourceUrl = `https://github.com/${repo}`;

export interface Release {
  version: string | null;
  arm64: string;
  x64: string;
}

const fallback: Release = { version: null, arm64: releasesPage, x64: releasesPage };

/** The newest version with both Mac downloads, from the release workflow's published index. */
export function pickRelease(index: unknown): Release | null {
  if (!index || typeof index !== 'object' || Array.isArray(index)) return null;
  const versions = index as Record<string, unknown>;
  const version = ['stable', 'nightly', 'canary']
    .map((channel) => versions[channel])
    .filter((entry): entry is string => typeof entry === 'string' && /^\d+\.\d+\.\d+$/.test(entry))
    .sort((left, right) => right.localeCompare(left, 'en', { numeric: true }))[0];
  if (!version) return null;
  const file = `${releasesPage}/download/v${version}/Handline-${version}`;
  return { version: `v${version}`, arm64: `${file}-arm64.dmg`, x64: `${file}-x64.dmg` };
}

export function useRelease(): Release {
  const [release, setRelease] = useState(fallback);
  useEffect(() => {
    const ctl = new AbortController();
    fetch(`https://raw.githubusercontent.com/${repo}/mac-release-index/channels.json`, { signal: ctl.signal })
      .then((r) => (r.ok ? r.json() : null))
      .then((index) => {
        const found = pickRelease(index);
        if (found) setRelease(found);
      })
      // If the index is unavailable, the buttons point at the releases page.
      .catch(() => undefined);
    return () => ctl.abort();
  }, []);
  return release;
}
