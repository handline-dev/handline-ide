import { describe, expect, it } from 'vitest';
import { asName, checkName, createParams, freeName, takenNames } from '#src/newTeam.ts';

describe('freeName', () => {
  it('keeps a free name and numbers a taken one past every taken number', () => {
    expect(freeName('writing', ['coding'])).toBe('writing');
    expect(freeName('writing', ['writing', 'writing-2'])).toBe('writing-3');
  });

  it('stays within 32 letters, never ending in a dash before its number', () => {
    const base = `${'a'.repeat(29)}-bc`;
    const name = freeName(base, [base.slice(0, 32)]);
    expect(name.length).toBeLessThanOrEqual(32);
    expect(name).toMatch(/^a+-2$/);
  });
});

describe('createParams', () => {
  it('sends a folder only when there is one', () => {
    expect(createParams('team', {})).toEqual({ name: 'team' });
    expect(createParams('site', { folder: '/x/site' })).toEqual({ name: 'site', folder: '/x/site' });
  });
});

describe('takenNames', () => {
  it('holds every name the daemon refuses a new workspace: a workspace, any agent, a handle', () => {
    const taken = takenNames([{ name: 'shop' }], [{ name: 'research' }], [{ handle: 'kim' }, { handle: null }]);
    expect(taken).toEqual(['shop', 'research', 'kim']);
    expect(freeName('research', taken)).toBe('research-2');
  });
});

describe('asName and checkName', () => {
  it('shows a typed name as it will be: lower case, spaces and underscores as dashes', () => {
    expect(asName('My App_Two')).toBe('my-app-two');
  });

  it('makes a typed name one the daemon takes, and says why one cannot be used', () => {
    expect(checkName('Mobile App!', [])).toEqual({ name: 'mobile-app', error: '' });
    expect(checkName('2fast', [])).toEqual({ name: 'fast', error: '' });
    expect(checkName('마케팅', []).error).toBe('Use letters a-z, digits and -');
    expect(checkName('shop', ['shop'])).toEqual({ name: 'shop', error: 'shop is in use' });
  });
});
