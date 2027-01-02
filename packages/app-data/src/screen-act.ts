/** What the apps call an agent's act on its screen. An act not listed is too short or too technical to name. */
const ACT: Record<string, string> = {
  button: 'pressing',
  click: 'clicking',
  download: 'downloading',
  drag: 'dragging',
  hover: 'hovering',
  install: 'installing',
  key: 'pressing',
  launch: 'launching',
  open: 'opening',
  openurl: 'opening',
  press: 'pressing',
  reload: 'reloading',
  rotate: 'rotating',
  scroll: 'scrolling',
  select: 'selecting',
  swipe: 'swiping',
  tap: 'tapping',
  type: 'typing',
  upload: 'uploading',
};
export const actWord = (act: string | undefined) => (act && ACT[act]) || 'using it';
