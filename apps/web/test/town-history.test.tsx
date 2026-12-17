import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { beforeEach, describe, expect, it } from 'vitest';
import { nav, resetNav } from '#src/layout/nav.ts';
import { dropNear, keepNear, stepTown, useTownHistory, type NearStop, type Place } from '#src/town/history.ts';
import { NONE, reduceWindows } from '#src/town/windows.ts';

const alone: Place = { house: 'a', from: null, windows: NONE };
const withTask: Place = { ...alone, windows: reduceWindows(NONE, { type: 'show', opens: 'task:1', title: 'One', side: 'right' }) };
const ada = { key: 'desk:ada', opens: 'chat:ada', title: 'ada', side: 'right' as const };

/** The town drawn at each place given in turn, and what the last Back or Forward brought. */
function town() {
  const brought: { place?: Place; near?: NearStop | null } = {};
  function Probe({ place }: { place: Place }) {
    useTownHistory(place, (p, near) => Object.assign(brought, { place: p, near }));
    return null;
  }
  const root = createRoot(document.createElement('div'));
  const draw = (place: Place) => act(() => root.render(<Probe place={place} />));
  /** A Back or Forward, drawn as the town draws it. */
  const go = (way: 'back' | 'forward') => {
    nav[way]();
    draw(brought.place!);
    return brought;
  };
  draw(alone);
  return { draw, go };
}

describe('the Nearby window in the steps', () => {
  beforeEach(() => {
    resetNav();
    nav.layout({ kind: 'pane', id: 'p', tabs: [], active: '' }, { push: false });
  });

  it('comes up again on Back from what was opened in it, and is shut on Forward, each time', () => {
    const { draw, go } = town();
    stepTown();
    keepNear(ada);
    draw(withTask);
    for (let i = 0; i < 2; i++) {
      expect(go('back')).toEqual({ place: alone, near: { ...ada, up: true } });
      expect(go('forward')).toEqual({ place: withTask, near: { ...ada, up: false } });
    }
  });

  it('is a step even when what it opens is on screen already', () => {
    const { draw, go } = town();
    stepTown();
    keepNear(ada);
    draw(alone);
    expect(go('back').near).toEqual({ ...ada, up: true });
  });

  it('stays away once it is shut or walked off from', () => {
    const { draw, go } = town();
    stepTown();
    keepNear(ada);
    draw(withTask);
    go('back');
    dropNear('desk:bo');
    expect(go('forward').near?.up).toBe(false);
    expect(go('back').near?.up).toBe(true);
    dropNear(ada.key);
    go('forward');
    expect(go('back').near).toBeNull();
  });

  it('is kept up where it is pinned, which is no step', () => {
    const { draw, go } = town();
    keepNear(ada);
    draw(withTask);
    stepTown();
    draw(alone);
    expect(go('back')).toEqual({ place: withTask, near: { ...ada, up: true } });
    expect(go('forward').near).toBeNull();
  });
});
