---
name: handline-screen
description: See and act in a native app window with hl screen (capture, click, type, key, scroll). Use hl browser for a web page and hl sim for a phone app first; never run screencapture from the shell.
---

# hl screen

Use `hl browser shot` for a web page and `hl sim screenshot` for a phone app. Only a native window needs this.

1. `hl screen list` prints each on-screen window: id, app, bundle id, and a title only for an app a person always allowed.
2. `hl screen shot --app <name> --why "<what for>"` saves that app's front window as a PNG at 1x and prints its path (`--window <id>` for a given one, `--full` at device pixels for small text). Look at the file.
3. To act: `hl screen see --app <name> --why "..."` prints the picture path and the element tree; then `hl screen click|type|key|scroll --app <name> --why "..."` with `--element <n>` (a point `--x --y` in picture pixels only as a fallback), `"<text>"` or `"<key>"`. It prints the changed tree lines and a fresh picture path; a person is asked for control of the app first (Allow until Stop), and password managers and quit or lock keys are refused.

The first capture of an app asks a person, with your reason: the command waits for the answer, up to an hour, so run it in the background; a command cut off withdraws the ask. Allow once or Always allow captures; Don't allow is the command's error, with their note. Handline takes the picture and records it, and macOS asks for screen recording once, for Handline Computer Use. Never run `screencapture` yourself: it makes macOS ask in the name of your terminal.
