// Which app window this page is. Imports nothing, so a layout can key itself by it as its module loads.

/** This page's window: `main`, or an extra window's id (the page is loaded with it). */
export const windowId = () => new URLSearchParams(window.location.search).get('window') ?? 'main';
/** Whether this is a window of moved tabs, not the main one. */
export const isExtraWindow = () => windowId() !== 'main';
/** The key this window's layout is kept under: the main window's is the one every earlier version kept. */
export const layoutKey = () => (isExtraWindow() ? `screen:${windowId()}` : 'screen');
