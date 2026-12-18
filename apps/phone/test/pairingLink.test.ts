import { expect, it } from 'vitest';
import { inviteLinkOf, isPairingLink } from '#src/pairingLink.ts';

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

it.each([
  [' https://handline.dev/join/tk1#from=Sam&cluster=Home ', 'https://handline.dev/join/tk1#from=Sam&cluster=Home'],
  [
    'handline://join/tk1#from=Sam&as=https%3A%2F%2Fstaging.example',
    'https://handline.dev/join/tk1#from=Sam&as=https%3A%2F%2Fstaging.example',
  ],
  ['handline://join/tk1', 'https://handline.dev/join/tk1'],
  ['https://handline.dev/join/', null],
  ['https://handline.dev/join/a/b', null],
  ['handline://pair?code=1', null],
  ['https://mac.local:7443/#pair=AB', null],
])('reads the invite in %s', (text, link) => {
  expect(inviteLinkOf(text)).toBe(link);
});
