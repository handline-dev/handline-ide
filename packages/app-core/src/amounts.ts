// The one text for an amount of money and for a size in bytes, so one figure reads the same on every screen and on the phone.
import { APP_LOCALE } from '#src/time.ts';

/** Dollars: cents under 100 ("$3.28"), whole and grouped from there ("$1,234"). */
export const usd = (n: number): string => `$${n < 100 ? n.toFixed(2) : Math.round(n).toLocaleString(APP_LOCALE)}`;

const KB = 2 ** 10;
const MB = 2 ** 20;
const GB = 2 ** 30;
const figure = (n: number, unit: number) => (n >= 10 * unit ? Math.round(n / unit) : (n / unit).toFixed(1));

/** Bytes as the shortest honest figure: 257 B, 1.5 KB, 420 MB, 3.6 GB. */
export function bytesText(n: number): string {
  if (n < KB) return `${n} B`;
  if (n < MB) return `${figure(n, KB)} KB`;
  if (n < GB) return `${figure(n, MB)} MB`;
  return `${figure(n, GB)} GB`;
}
