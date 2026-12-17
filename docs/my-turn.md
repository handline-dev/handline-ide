# What to look at now

The app tells the person what waits on them, in one place, with one primary action per item.

## What exists

- **Requests** groups what waits: Your turn, Notes, and Later (an item put off until a time or until a task is done,
  `packages/app-core/src/later.ts`). `requests.view` answers the whole tab in one read, sections decided by the daemon: the turn,
  the machine's alerts (the bar's bell), the rows put off (by the person's Later, or until the day an agent dated its ask from), the decisions, and the counts; any
  change to it is a `for_you` event, and the last event of a change carries the rows that changed, so the app patches the tab
  instead of reading it again.
- **One count, one set of words:** the daemon counts the turn (`counts.turn`) and says what each row asks (`need`: approval,
  decision, question, permission, proposal, review). The sidebar, the Town board, the daily report, the tray and the dock badge
  show that count summed over clusters, under the name Your turn (`apps/web/src/requests/words.ts`); the badge takes it from
  each `for_you` event.
- **Usage:** each account's 5-hour and week gauges with their reset times, and the Outlook page's guess of when a week
  runs out at the pace so far (`stats.outlook`, `runs_out_in_seconds`).
- **A stop time per account, under its 5-hour gauge** (Usage, and Settings > Accounts): "agents stop at 17:40 at this
  rate (in 1h 52m)", when the window fills before it resets at its use over the last day.

  - The time is the daemon's: `five_runs_out_at` of the account's row in `stats.outlook`'s `by_account`, a timestamp or
    null. It is null when the reading is stale, there is no burn, the window resets first, or the account has no 5-hour
    window; then no line is shown, never "safe". A time that has passed shows no line either: the gauge says the rest.
  - A stop time is a warning (amber), since it is before the reset; it is red from 95% of the window used or under 15
    minutes to go. The client applies these thresholds (`stopTime`, `packages/app-core/src/outlook.ts`). The gauges
    keep their own colours.
