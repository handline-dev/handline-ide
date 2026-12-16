/** Whether `text` reads as a link Connect a device gives: a handline://pair link, or a web link with its code after #pair=. */
export function isPairingLink(text: string): boolean {
  const t = text.trim();
  return /^handline:\/\/pair\?\S+$/i.test(t) || /^https?:\/\/[^\s#]+#\S*\bpair=\S+$/i.test(t);
}
