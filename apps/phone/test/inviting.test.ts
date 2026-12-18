import { describe, expect, it, vi } from 'vitest';

vi.mock('react-native', () => ({ Alert: { alert: vi.fn() } }));
const { inviteFacts } = await import('#src/join/inviting.ts');

describe('inviteFacts', () => {
  it('reads the cluster, who invites and the role from the fragment', () => {
    expect(inviteFacts('https://handline.dev/join/t1#from=Mina&cluster=Blue%20Harbor&role=member')).toEqual({
      cluster: 'Blue Harbor',
      from: 'Mina',
      role: 'Member',
    });
  });
  it('names no role it does not know', () => {
    expect(inviteFacts('https://handline.dev/join/t1').role).toBeNull();
  });
});
