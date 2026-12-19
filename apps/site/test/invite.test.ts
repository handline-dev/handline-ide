import { expect, test } from 'vitest';
import { readInvite } from '#src/invite.ts';

test('an invite link gives its names and role, and the app gets the same ticket and fragment', () => {
  const hash = '#as=https%3A%2F%2Faccounts.test&cluster=Misty+Lake&from=Sam+%26+Co&role=member';
  expect(readInvite({ pathname: '/join/tk1', hash })).toEqual({
    from: 'Sam & Co',
    cluster: 'Misty Lake',
    role: 'Member',
    until: '',
    link: `https://handline.dev/join/tk1${hash}`,
    openUrl: `handline://join/tk1${hash}`,
  });
});

test('a link with no fragment or an unknown role still opens the app', () => {
  expect(readInvite({ pathname: '/join/tk1', hash: '' })).toMatchObject({
    from: '',
    cluster: '',
    role: '',
    until: '',
    openUrl: 'handline://join/tk1',
  });
  expect(readInvite({ pathname: '/join/tk1', hash: '#role=admin' })?.role).toBe('');
});

test('any other page is no invite', () => {
  for (const pathname of ['/', '/join', '/join/', '/join/a/b', '/x/join/a']) expect(readInvite({ pathname, hash: '' })).toBeNull();
});

test('until names the day the invite stops working', () => {
  const until = String(Date.UTC(2026, 11, 26, 12) / 1000);
  expect(readInvite({ pathname: '/join/tk1', hash: `#until=${until}` })?.until).toBe('Dec 26');
  expect(readInvite({ pathname: '/join/tk1', hash: '#until=soon' })?.until).toBe('');
});
