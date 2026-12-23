/** The size of the still on a card (PlaceStill.tsx): a thumbnail beside the card's rows, or the card's width once enlarged. */
export const stillSize = (large: boolean) => (large ? 'h-70 w-full rounded-lg' : 'h-22 w-50 rounded-lg');

/** The still while it is drawn, or Town's code for it still loads. */
export const StillLoading = ({ large = false }: { large?: boolean }) => (
  <div
    aria-busy="true"
    aria-label="Loading"
    className={`${stillSize(large)} shrink-0 animate-pulse bg-border motion-reduce:animate-none`}
  />
);
