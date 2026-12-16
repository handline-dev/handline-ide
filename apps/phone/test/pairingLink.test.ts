import { expect, it } from 'vitest';
import { isPairingLink } from '#src/pairingLink.ts';

it.each([
  ['handline://pair?host=mac.local:7443&code=12', true],
  [' https://mac.tail1.ts.net:7443/#pair=AB-12&fp=00&nk=x&tk=y ', true],
  ['http://192.168.0.5:7443/#fp=00&pair=AB', true],
  ['https://example.com/', false],
  ['handline://open?x=1', false],
  ['a word', false],
  ['', false],
])('reads %s', (text, is) => {
  expect(isPairingLink(text)).toBe(is);
});
