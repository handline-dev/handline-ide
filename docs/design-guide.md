# Design guide

What a screen in the app must match before it is shown for review. The agreed picture is the spec; this file
is what the picture leaves unsaid. Values live in code, not here: `apps/web/src/styles.css` holds every colour,
text size, radius and shadow, and the components in `apps/web/src/ui` and `apps/web/src/settings` hold the
looks. When this file and the code disagree, the code wins and this file is fixed.

## The agreed picture is the spec

- Build what the picture shows, at the same width: the same text size and weight, the same colour role, the
  same order and alignment, the same gaps. A picture drawn on the running app names its classes in the
  design task; use those classes, not near ones.
- A difference you think is better is a question on the task, not a change in the build.
- Before handing the work on, put the built screen beside the agreed picture at the same width and read them
  row by row: text sizes, weights, colours, where each button sits, gaps between rows, what wraps. Any
  difference is fixed or asked about first.

## Tokens

- Text: `text-xs` (11px), `text-sm` (13px), `text-base` (14px), `text-lg` (16px). No other sizes and no
  arbitrary `text-[..]`: the theme defines only these four, so `text-xl` and up draw nothing. A page title
  comes from its frame (`SettingsPage`, `Page`), a section heading from `Section`.
- Colour roles only: `fg`, `muted`, `accent`, `danger`, `warning`, `success`, `bg`, `surface`, `hover`,
  `selected`, `border`. Tailwind's palette is switched off; never a hex or oklch value in a component.
- Radius: `rounded-md` for buttons and fields, `rounded-xl` for a Settings group of rows (`Section`),
  `rounded-full` for faces and dots.
- No shadows beyond the popover surface; hover is a fill (`hover:bg-hover`), never a lift or a shift.

## Layout

- Inside the app, separate content with lines (`divide-y divide-border`) and spacing, not with cards. A
  card is for a page that stands alone (sign-in, invite, error) and for a Settings group of rows.
- Padding is tight: a row is `px-4 py-2.5`/`py-3`; a field has no extra inner room. Empty space must have a
  reason.
- Nothing moves on hover, nothing overflows its row, a chat stays at the bottom.
- An action sits beside what it acts on. A wide row does not push its action to a far edge away from its
  name without a reason; ask the designer for the whole-app rule before changing that pattern on one row.
- A dialog: the one thing to do bottom right, close with the X top right, no footer Close. A step's own
  button sits under its text.
- A text box opens when it is needed (Send back opens one under its button), not always on view.

## States

- A button shows loading until its action is done; a blue primary button carries an icon.
- An error inside a sheet or dialog is a soft red card (icon, one plain line, Details on the right) above the
  buttons, keeping what was typed (`FailureCard`). A toast carries one short line.
- A list that loads shows a skeleton shaped like what comes (`Loading`), never "empty" first.
- One term, one colour and one icon for one concept everywhere.

## Use the shared piece

Before drawing or building a new element, find the one that does the same kind of thing and use it:

| Need | Use |
| --- | --- |
| A Settings screen | `SettingsPage`, rows in `Section` (`settings/RegistryRow.tsx`) |
| A page in the app body | `Page` |
| A button / an icon button | `Button` / `IconButton` |
| A floating panel, a menu | `Popover`, `Menu` |
| Content that opens in place | `Disclosure` |
| One of a few choices | `Segmented` (a row of words) or `ChoiceList` (full-width rows) |
| On/off | `Toggle` |
| A labelled input | `Field` |
| A flow of steps | `StepModal` |
| Someone (agent or person) | `Face` |
| A failed last try on a row | `DidntLine` |
| An error in a dialog | `FailureCard` |
| How full something is | `Meter` |
| An empty list | `Empty` |

A second look for the same thing is a bug: give each kind of message its own look, and the same kind the
same look on every screen.

## Copy

Plain, short English as a user reads it; no internal names. Drop labels and explanations the screen does not
need. More in `docs/copy.md`.
