// The marks over an agent's figure, and how tall one is drawn.

/** A person's speech bubble, and the same bubble in blue with three dots: one with messages to the founder unread. */
export const BUBBLE = `${import.meta.env.BASE_URL}town/bubble.png`;
export const MAIL_BUBBLE = `${import.meta.env.BASE_URL}town/mail.png`;
/** How tall a walking person stands on the founder's sheets (look.ts), in sheet pixels: a sheet without its own `tall` is drawn to it. */
export const SHEET = { walk: 183 } as const;
