import { useEffect, useState } from 'react';

const repo = 'handline-dev/handline-ide';
export const releasesPage = `https://github.com/${repo}/releases`;
export const sourceUrl = `https://github.com/${repo}`;

export interface Release {
  version: string | null;
  arm64: string;
  x64: string;
}

interface Asset {
  name: string;
  browser_download_url: string;
}

const fallback: Release = { version: null, arm64: releasesPage, x64: releasesPage };

/** The newest release that carries both Mac files. The links go to the files themselves, so GitHub's download count is the install count. */
export function pickRelease(releases: { tag_name: string; assets: Asset[] }[]): Release | null {
  for (const r of releases) {
    const dmg = (arch: string) => r.assets.find((a) => a.name.endsWith(`-${arch}.dmg`))?.browser_download_url;
    const arm64 = dmg('arm64');
    const x64 = dmg('x64');
    if (arm64 && x64) return { version: r.tag_name, arm64, x64 };
  }
  return null;
}

export function useRelease(): Release {
  const [release, setRelease] = useState(fallback);
  useEffect(() => {
    const ctl = new AbortController();
    fetch(`https://api.github.com/repos/${repo}/releases?per_page=5`, { signal: ctl.signal })
      .then((r) => (r.ok ? r.json() : []))
      .then((list) => {
        const found = Array.isArray(list) ? pickRelease(list) : null;
        if (found) setRelease(found);
      })
      // Offline or rate-limited: the buttons keep pointing at the releases page.
      .catch(() => undefined);
    return () => ctl.abort();
  }, []);
  return release;
}
