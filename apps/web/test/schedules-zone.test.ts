import { describe, expect, it } from 'vitest';
import { nextWord, zoneNote } from '@handline/app-core/shared';

const CLOCK = 'Runs on';

describe('the zone a schedule runs in', () => {
  it('writes an offset as people do, east and west, with its minutes when it has them', () => {
    const offset = (offset_min: number) =>
      zoneNote({ name: '', offset_min }, offset_min + 60)
        ?.replace(`${CLOCK} `, '')
        .split(' ')[0];
    expect([540, 0, -480, 330, -210].map(offset)).toEqual(['UTC+9', 'UTC+0', 'UTC-8', 'UTC+5:30', 'UTC-3:30']);
  });
  it('says nothing to a reader in the machine zone, and names the machine clock to one elsewhere', () => {
    expect(zoneNote({ name: 'KST', offset_min: 540 }, 540)).toBeUndefined();
    expect(zoneNote({ name: 'KST', offset_min: 540 }, -480)).toBe(`${CLOCK} KST, UTC+9 time · Next and Last in yours`);
  });
  it('says a zone that has no name of its own by its offset once', () => {
    for (const name of ['+09', 'GMT+9', 'UTC+9', ''])
      expect(zoneNote({ name, offset_min: 540 }, 0)).toBe(`${CLOCK} UTC+9 time · Next and Last in yours`);
    expect(zoneNote({ name: 'UTC', offset_min: 0 }, 60)).toBe(`${CLOCK} UTC+0 time · Next and Last in yours`);
  });
});

describe('when a schedule is sent next', () => {
  const now = new Date(2026, 10, 27, 23, 50).getTime();
  it('says today and tomorrow by the calendar day, on the 24-hour clock', () => {
    expect(nextWord(new Date(2026, 10, 27, 23, 55).toISOString(), now)).toBe('Today 23:55');
    // twenty minutes on, and a day later by the calendar
    expect(nextWord(new Date(2026, 10, 28, 0, 10).toISOString(), now)).toBe('Tomorrow 00:10');
    expect(nextWord(new Date(2026, 10, 28, 17, 5).toISOString(), now)).toBe('Tomorrow 17:05');
  });
  it('names the day from the day after tomorrow on', () => {
    const word = nextWord(new Date(2026, 10, 30, 9, 30).toISOString(), now);
    expect(word).toMatch(/30.* 09:30$/);
    expect(word).not.toMatch(/Today|Tomorrow/);
  });
});
