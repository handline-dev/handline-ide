// A settings detail page's navigation bar, at the top of the page under the tab bar: back to its list, and the page's name.
import { ChevronLeft } from 'lucide-react';
import type { ReactNode } from 'react';

/** A settings detail page's bar, as a phone's navigation bar: "‹ Devices" at the left goes back to the list, the page's icon and
 *  name in the middle. */
export function SettingsBar({
  title,
  icon,
  rename,
  back,
  backTo,
  end,
}: {
  title: ReactNode;
  icon?: ReactNode;
  /** The button right after the name. */
  rename?: ReactNode;
  back: () => void;
  backTo: string;
  /** The page's own controls, at the right of the bar. */
  end?: ReactNode;
}) {
  return (
    <div className="flex w-full flex-col items-start gap-1">
      <BackLink to={backTo} back={back} />
      <span className="flex w-full min-w-0 items-center gap-2">
        <span className="flex min-w-0 flex-1 items-center gap-2 font-semibold text-fg">
          {icon}
          <span className="truncate">{title}</span>
          {rename}
        </span>
        {end}
      </span>
    </div>
  );
}

/** "‹ Devices": back to where a detail page was opened from. */
export function BackLink({ to, back }: { to: string; back: () => void }) {
  return (
    <span className="-ml-1 flex min-w-0">
      <button
        type="button"
        onClick={back}
        className="app-no-drag flex min-w-0 items-center gap-0.5 rounded-md py-1 pr-2 text-sm text-accent hover:text-fg"
      >
        <ChevronLeft size={18} className="shrink-0" />
        <span className="truncate">{to}</span>
      </button>
    </span>
  );
}
