/** The one-time code a fake codex login shows. */
export const DEVICE_CODE = 'FAKE-1234';

/** What a started login's reply says of the page to sign in on. */
export function loginPage({ vendor, login_id, remote }: { vendor?: string; login_id: string; remote: boolean }) {
  if (vendor === 'codex') return { url: 'https://auth.example/codex/device', device_code: DEVICE_CODE };
  const url = `https://login.example/authorize?login=${login_id}`;
  // The CLI opens its own page on the daemon's machine only.
  return remote ? { url } : { url, browser_opened: true };
}
