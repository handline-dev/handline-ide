// A secret's value read from a file on this Mac: its text, or the one reason it cannot be used.

export const MAX_SECRET_FILE = 64 * 1024;

export type FileRead = { value: string } | { error: string };

/** The file's text, refused when it is empty, over 64 KB, not text, or cannot be read. */
export async function readSecretFile(f: Blob): Promise<FileRead> {
  if (f.size === 0) return { error: 'The file is empty' };
  if (f.size > MAX_SECRET_FILE) return { error: 'Over 64 KB' };
  let value: string;
  try {
    value = await f.text();
  } catch {
    return { error: "Can't read the file" };
  }
  // A NUL or a byte that is not UTF-8 (read as U+FFFD) says it is binary.
  if (value.includes('\0') || value.includes('�')) return { error: 'Not a text file' };
  return { value };
}

/** A small size as the box shows it: 257 B, 1.2 KB. */
export const sizeText = (n: number): string => (n < 1024 ? `${n} B` : `${(n / 1024).toFixed(1)} KB`);

/** The picker's first filter for a secret's name: a name ending _P8 is an Apple key file. A hint; every file stays one pick away. */
export const acceptFor = (name: string): string | undefined => (/_P8$/i.test(name) ? '.p8' : undefined);
