/** The size of the still on a card (PlaceStill.tsx): a picture's thumbnail beside it is as high. */
export const STILL_SIZE = 'h-40 w-70 max-w-full rounded-lg';

/** The still while it is drawn, or Town's code for it still loads. */
export const StillLoading = () => (
  <div aria-busy="true" aria-label="Loading" className={`${STILL_SIZE} animate-pulse bg-border motion-reduce:animate-none`} />
);
