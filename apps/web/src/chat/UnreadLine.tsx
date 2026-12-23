/** The line across the chat where what the person has not read starts: a hairline each side of its label. */
export function UnreadLine() {
  return (
    <div data-unread className="flex items-center gap-3 pb-1.5 pt-2.5 text-xs font-medium text-accent">
      <div className="h-px flex-1 bg-accent" />
      Unread from here
      <div className="h-px flex-1 bg-accent" />
    </div>
  );
}
