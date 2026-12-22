import { act, useEffect } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { nav } from '#src/layout/nav.ts';
import { PaneFocused } from '#src/layout/openTab.tsx';
import type { SettingsTarget } from '#src/settings/open.ts';
import { useSettingsSteps } from '#src/settings/steps.ts';

let root: Root;
const seen: { at?: ReturnType<typeof useSettingsSteps> } = {};
const place = () => seen.at!.place;
const go: ReturnType<typeof useSettingsSteps>['go'] = (p) => seen.at!.go(p);
type Props = { to: SettingsTarget; opening: number; inWindow: boolean };
function Probe(p: Props) {
  const at = useSettingsSteps(p);
  useEffect(() => {
    seen.at = at;
  });
  return null;
}
const draw = ({ focused = false, ...p }: Partial<Props> & { focused?: boolean }) =>
  act(async () =>
    root.render(
      <PaneFocused.Provider value={focused}>
        <Probe to={{}} opening={1} inWindow={false} {...p} />
      </PaneFocused.Provider>,
    ),
  );
const press = async (by: 'back' | 'forward') => {
  let did = false;
  await act(async () => void (did = nav[by]()));
  return did;
};
/** The screen behind Settings: its Back must never run. */
const behind = { can: () => true, go: vi.fn(() => true) };
let leave: () => void;
beforeEach(() => {
  localStorage.clear();
  behind.go.mockClear();
  leave = nav.walk(behind);
  root = createRoot(document.createElement('div'));
});
afterEach(async () => {
  await act(async () => root.unmount());
  leave();
});

describe('Back and Forward in Settings', () => {
  it('walk its sections and details, and stop at the first page without moving what is behind', async () => {
    await draw({});
    await act(async () => go({ section: 'devices' }));
    await act(async () => go({ device: 'd1' }));
    await press('back');
    expect(place()).toMatchObject({ section: 'devices', device: '' });
    await press('back');
    expect(place().section).toBe('general');
    // Taken, so the browser's own Back does not leave the page.
    expect(await press('back')).toBe(true);
    expect(place().section).toBe('general');
    await press('forward');
    await press('forward');
    expect(place()).toMatchObject({ section: 'devices', device: 'd1' });
    expect(behind.go).not.toHaveBeenCalled();
  });

  it('take a link followed inside Settings as a step, and give the walk back when it closes', async () => {
    await draw({ to: { section: 'devices', device: 'd1' } });
    await draw({ to: { section: 'accounts' }, opening: 2 });
    expect(place().section).toBe('accounts');
    await press('back');
    expect(place()).toMatchObject({ section: 'devices', device: 'd1' });
    await act(async () => root.render(null));
    await press('back');
    expect(behind.go).toHaveBeenCalledOnce();
  });

  it('stay in front of a screen that comes up under Settings later', async () => {
    await draw({});
    await act(async () => go({ section: 'sharing' }));
    const later = nav.walk(behind);
    await press('back');
    later();
    expect(place().section).toBe('general');
    expect(behind.go).not.toHaveBeenCalled();
  });

  it('leave a device only while its page shows, so a removal that ends late moves nothing', async () => {
    await draw({ to: { section: 'devices', device: 'd1' } });
    const { closeDevice } = seen.at!;
    await act(async () => go({ section: 'sharing' }));
    await act(async () => closeDevice('d1'));
    expect(place().section).toBe('sharing');
    await press('back');
    await act(async () => closeDevice('d1'));
    expect(place()).toMatchObject({ section: 'devices', device: '' });
  });

  it('in a town window are offered to the town only while the window has the keys', async () => {
    await draw({ inWindow: true, focused: true });
    await act(async () => go({ section: 'sharing' }));
    expect(nav.page()?.can(-1)).toBe(true);
    await draw({ inWindow: true });
    expect(nav.page()).toBeNull();
    await draw({ inWindow: true, focused: true });
    await act(async () => void nav.page()?.go(-1));
    expect(place().section).toBe('general');
  });
});
