import { setTimeout as sleep } from 'node:timers/promises';
import { Missing } from './results.mjs';

export async function until(what, timeout, read) {
  const end = Date.now() + timeout;
  let lastError;
  do {
    try {
      const value = await read();
      lastError = undefined;
      if (value) return value;
    } catch (error) { lastError = error; }
    await sleep(250);
  } while (Date.now() < end);
  if (lastError) throw lastError;
  throw new Missing(`timed out waiting for ${what}`);
}
