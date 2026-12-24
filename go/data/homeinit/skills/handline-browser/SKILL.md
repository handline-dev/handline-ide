---
name: handline-browser
description: Drive a web browser with hl browser - open a page, read its text or accessibility tree, click, type, press keys, hover, drag, select, scroll, go back, use tabs, upload and download files, answer dialogs, read the console and network, run a script, save a screenshot. Use whenever you need to look at, test or take a picture of a web page or web app, local or on the internet.
---

# hl browser

With the app running on your machine, a web tab beside your chat that the person sees: you share it: their click or key in it pauses you (`<person> has the page`) until they go back to anything else in the app, or the page loads another address after they typed a password. Otherwise, or with `open --own`, your own Chrome, headless unless shown. No other agent shares yours; it keeps its page between commands and goes when your session ends. A target is a ref from `read --tree` (`e12`) or a CSS selector. Each verb below follows `hl browser`; `hl browser` alone lists them all.

- `open <url>`, also for a page a person is to use (`--show` shows your own window when there is no web tab; `--own` is your own headless Chrome, for a control a web tab lacks); `read --tree` lists elements with refs (read again after a load); plain `read` is the text.
- `click e12`, `type e7 "hello" --enter`, `press Shift+Tab`, `hover e3`, `drag e3 e9`, `select e5 Green`.
- `scroll down [600] [--in e4]`; `back`, `forward`, `reload`; `viewport 390 844`.
- `wait --text "Saved"` or `wait '#result'` (10 s unless `--timeout 30s`).
- `tab` lists tabs (the app's web tabs, yours first); `tab 2` drives one, a tab the person opened too; `tab close 2`; `tab new <url>` in your own Chrome.
- `list` shows what is open, its tabs and who has it or watches it; it acts on nothing, so it works while a person has the page.
- `upload e8 file.pdf` and `download e6 [dir]` use paths inside your worktree.
- A dialog the page opens is answered at once and printed; `dialog accept [reply]` or `dialog dismiss` (the default) sets the answer.
- `console` shows the page's logs and errors, `network` what it loaded; `eval "document.title"` runs a script; `shot out.png [--page] [--full]` saves a PNG at 1x (`--page` the whole page, `--full` at device pixels for small text).
- A page that needs a person to sign in: `login "<what to sign in to>"` shows it on your page and waits until they have signed in and given the page back (it says `still waiting` after a few minutes: run it again); you never get their password. If the owner stopped your use of the tab, every verb says so: `open <url>` opens a new one.
- `close` lets go of the web tab (closing it if it was opened for you), or closes your Chrome.
