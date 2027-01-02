package main

// usages is each verb's form and one example, printed when its arguments are refused: "<verb> <sub>" first, then "<verb>".
var usages = map[string][2]string{
	"say":      {`hl say <target> "<text>" [--parent <msg>] [--file PATH] [--attach FILE] (chat, queued until the target takes it; on a task, write a comment)`, `hl say builder "the build machine is free again"`},
	"read":     {`hl read <msg> [--wait] [--timeout <span>]`, `hl read msg_1a2b3c4`},
	"inbox":    {`hl inbox [--all] [--wait] [--timeout <span>]`, `hl inbox --all`},
	"withdraw": {`hl withdraw <msg> [--reason "<why>"]`, `hl withdraw msg_1a2b3c4 --reason "sent to the wrong agent"`},
	"progress": {`hl progress [--done N --of M] "<done: ... left: ...>"`, `hl progress --done 3 --of 5 "wiring the gate"`},
	"load":     {`hl load [--agent <name>]`, `hl load`},
	"chats":    {`hl chats list [--folder <path>] [--since 30d] [--machine <node id>]   |   hl chats read <id> [--page N]   |   hl chats search <words>... [--folder <path>] [--since 30d]   |   hl chats continue <id> [--agent <name>] [--machine <node id>]   (continue: the agent writes a handoff from the chat and restarts fresh from it, waiting for its turn to end; the person's own Claude Code and Codex chats, where they are kept: a page is what was said and one line per command run or file edited, no tool output)`, `hl chats read 3f2a9c1e --page 2`},
	"traffic":  {`hl traffic [--days N]`, `hl traffic --days 7`},
	"daemon":   {`hl daemon pause [--until <time>]   |   hl daemon resume   |   hl daemon slow [<id>]: the spells of slow requests recorded while the setting slow_watch is on; with an id, all that was recorded of one`, `hl daemon slow 3`},
	"desk":     {`hl desk list [<repo>]   |   hl desk pin <desk> <agent|founder>   |   hl desk unpin <desk>`, `hl desk pin lead-3f9a2c founder`},
	"lesson":   {`hl lesson add "<what to do differently>" --task T<n> [--about founder --said <comment|msg>]   |   hl lesson merge <id> <id>... "<one lesson for them>" [--about founder --said <comment|msg>]   |   hl lesson list [<agent>|founder]`, `hl lesson add "show the screen in both themes" --task T12`}, // local-ref-ok: the usage example
	"prefs":    {`hl prefs [agent]`, `hl prefs ui`},
	"github":   {`hl github [list]   |   hl github connect [--machine <node id>]: connect your own GitHub account, on this machine or another of the team`, `hl github connect`},
	"secrets":  {`hl secrets [--agent <name> | --workspace <name>]: the founder's secrets by name (never a value) and where each is kept; with --agent, those its sessions get`, `hl secrets --agent ui`},
	"settings": {`hl settings [list] [--changed]   |   hl settings set <key> <value>   |   hl settings reset <key>; each with at most one of --agent <name>, --workspace <name>, --device <node id>, --account <name> (none: the team); an agent's change is asked of the owner and waits for their OK`, `hl settings set effort high --agent ui`},
	"team":     {`hl team [--agent <name>]   (who you may reach, under the groups your workspace puts its agents in)   |   hl team templates [<key>]   (the shipped team templates to read before proposing agents: a key and one line each, or the one named whole)`, `hl team`},
	"group":    {`hl group <new|move|rename|remove|undo|history> ...   (the groups your workspace's agents are put in; a change takes --say "<why>", history --json; the founder adds --workspace w<n>)`, `hl group history`},
	"agent":    {`hl agent <name|workspace/name> [--log [--since <span>]]   (what it does now, its device, what its account has left and the tasks that wait for it; --log: what happened to it, oldest first: sessions, work delivered, why it waited, failures; the last 40 lines, or those of --since)`, `hl agent ui-2 --log --since 2h`},
	"browser": {`hl browser <verb>, a target being a ref from read --tree (e12) or a CSS selector:
  open <url> [--show|--own]            load a page; --show shows your own window when no web tab; --own is your own headless Chrome
  read [--tree]                        the visible text, or the elements with their refs
  click <target>                       click it
  type <target> "<text>" [--enter]     type into it
  press <key>                          a key or combination in the focused element: Enter, Tab, Escape, ArrowDown, Shift+Tab, Meta+a
  hover <target>                       move the mouse over it
  drag <target> <onto>                 drag it onto another
  select <target> <value|label>        pick an option of a select
  scroll up|down|left|right [<px>] [--in <target>]   most of a screen unless px; --in scrolls that element
  wait (<target> | --text "<text>") [--timeout <span>]
  back | forward | reload              move in the page's history, or load it again
  tab [new [<url>] | <n> | close <n>]  list the tabs, open one, work in tab n, close it
  viewport <width> <height>            size the page's window
  upload <target> <file>...            files from the worktree into a file input
  download <target> [<dir>] [--timeout <span>]   click it and save the file in the worktree
  dialog accept [<reply>] | dismiss    how the page's alerts, confirms and prompts are answered (dismissed at first)
  console                              the page's console messages and errors
  network                              what the page loaded: status, kind, time, address
  eval "<script>"                      run a script in the page
  shot <file.png> [--page] [--full]    save a screenshot at 1x; --page the whole page, --full at device pixels
  close`,
		`hl browser click e12`},
	"use":        {`hl use <run|port>... -- <command...>   |   hl use <run|port> --hold   |   hl use --release [<run|port>]   |   hl use --extend [<run|port>]   |   hl use add|remove|list`, `hl use xcode port -- npm run e2e`},
	"use add":    {`hl use add <name> --cmd <command> [--cmd <command>]... [--at-once N] [--mac | --workspace <w>] --why "<why>" (a command: a program, a program and its first words, a script path, or @build-test, @simulator, @browser)`, `hl use add xcode --cmd xcodebuild --mac --why "one build at a time keeps the fans down"`},
	"use remove": {`hl use remove <name> [--mac | --workspace <w>]`, `hl use remove xcode --mac`},
	"use list":   {`hl use list`, `hl use list`},
	"screen":     {`hl screen list   |   hl screen shot --app <name> [--window <id>] --why "<what for>" [--full]   (a native window saved as a PNG at 1x, --full at device pixels, its path printed; a person is asked first for an app not always allowed; for a web page use hl browser, for a phone app hl sim)`, `hl screen shot --app Finder --why "check the download finished"`},
	"sim":        {`hl sim list   |   hl sim boot <device> [--wait <span>] (waits while another holds it)   |   hl sim install <app>   |   hl sim launch <bundle id|package>   |   hl sim tree [--json]   |   hl sim tap (<x> <y> | --label L | --id I | --text T)   |   hl sim swipe (up|down|left|right | <x1> <y1> <x2> <y2>) [--for <span>] [--hold <span>] (--for: time first point to last; --hold: finger rests on the last point)   |   hl sim type "<text>"   |   hl sim button <name>   |   hl sim rotate <portrait|left|right|upsidedown>   |   hl sim screenshot <file.png> [--full] (1x; --full at device pixels)   |   hl sim record <file.mp4> | record stop (one per device; ends with the hold)   |   hl sim open <url>   |   hl sim stop <bundle id|package>   |   hl sim uninstall <bundle id|package>   |   hl sim appearance <light|dark>   |   hl sim shutdown [<device>]   (a command after boot takes --device <name|id> when you hold more than one)`, `hl sim tap --label "General"`},
	"detach":     {`hl detach [--log FILE] [--asked "REASON"] -- <command...>   (runs a background job that outlives this command, such as one a git hook starts, and keeps it yours while it lives; prints its pid. What an agent leaves running is stopped once it has no session: --asked, with why in one line, keeps a job the person asked for until they stop it)`, `hl detach --log /tmp/tour.log -- ./tools/film-tour.sh`},
	"version":    {`hl version`, `hl version`},
	"land":       {`hl land check [<commit>]   (a workspace's land_check: refuses a push whose screen work no OK was given for; the commit is HEAD by default)`, `hl land check`},
	"handoff":    {`hl handoff slow [--since <span>] [--agent <name>]`, `hl handoff slow --since 7d`},
	"chat":       {`hl chat search "<text>" [--with <name>] [--since <span>] [--limit N]`, `hl chat search "nav order" --with handline --since 2d`},
	"task":       {`hl task <new|show|list|board|done|handoff|pass|back|edit|comment|begin|start|reopen|release|discard|accept|reject|queue|draft|ok|merge|request> ...`, `hl task show T12`}, // local-ref-ok: the usage example
	"task new": {`hl task new --assign <agent> -t <span> "<title>" "<body>" [--owner <agent>] [--parent T<n> | --no-parent (while your task is a request, new work goes under it unless you say this; --parent makes it wait)] [--request T<n> (serve the request; for a new story, go under it without making it wait)] [--blocked-by T<n>] [--priority 1-3] [--estimate N] [--expects report|decision] [--tag T] [--file PATH] [--draft (nobody is asked until it is queued)] [--this-device (start it on the machine you give it from, not on a shared one)] [--say "<text>" (tell the founder of it, on its card in your chat)] [--line "<text>" (a done line, numbered in order; repeat)] [--covers 1,3 (the parent's lines it carries)]`,
		`hl task new --assign pc -t 2h "Fix the sidebar" "The badge overlaps the name"`},
	"task show":  {`hl task show T<n>`, `hl task show T12`},
	"task list":  {`hl task list [--assign <agent>] [--owner <agent>] [--state <state>] [--tag T] [--all] [--everyone]`, `hl task list --state doing`},
	"task board": {`hl task board [--everyone]`, `hl task board`},
	"task done":  {`hl task done T<n> "<evidence>" [--request <msg>] [--repo PATH] [--commit SHA] [--branch NAME] [--shot FILE] [--answer N=test:<name>|N=picture:<file>] (a request story with given work open ends its own part and returns when that work ends; --branch names the branch when it is not checked out; a sub-task answers the done lines it covers with a test or --shot)`, `hl task done T12 "PR #400 (sha 1a2b3c4), tests green"`}, // local-ref-ok: the usage example
	"task handoff": {`hl task handoff T<n> <agent> "<note>" [--file PATH] [--attach FILE] [--summary "<what changes for the founder, one line>" --before "<how it was>" --why "<for a fix the cause found, else when the founder meets it and what it is for>" --now "<how it is now>"] [--answer N=test:<name>|N=picture:<file>] [--branch NAME] [--no-screen "<why nothing on a screen changes>"] (gives the task away; the founder's decision is hl task comment T<n> add "..." --turn human;` +
		` a story's sub-task or a screen change handed to the land_by agent waits for the founder's OK first, the note and --attach files, pictures, an M4A/MP3/WAV sound or an MP4/MOV video with a same-named picture as its poster, its result;` +
		` --summary, --before, --why and --now, one line each in the founder's language, go only with a finish to the land_by agent that comes before the founder, and its Ready leads with them; a workspace with summary_required on refuses such a finish without them;` +
		` a fix to a screen with --attach before.png --attach after.png after you ran the ui-fresh-eyes subagent on exactly those pictures, goes on with an automatic approval;` +
		` screen work that draws nothing goes with --no-screen "<one line why>" in place of pictures; drawing files require the screen checker to confirm it for automatic approval. Text, colour or motion changes are screen changes even in plain .ts files and cannot use --no-screen;` +
		` a sub-task handed to the land_by agent answers each done line it covers with --answer, repeated: a test its change adds or whose body it changes, or a picture it attaches;` +
		` a finish to the land_by agent records the task's change from the branch checked out in your worktree, or the one --branch names)`, `hl task handoff T12 builder "the parser half is yours"`}, // local-ref-ok: the usage example
	"task turn": {`hl task turn ... is gone: hl task comment T<n> add "<text>" --turn <agent|human> [--done "<evidence>"]`,
		`hl task comment T12 add "Ship to beta now, or after the fix? I recommend now." --turn human`},
	"task pass": {`hl task pass T<n> ["<note>"] (your turn is done; the task goes back to the one below. With a note, takes back the turn or Ready you put on a person)`, `hl task pass T12 "reviewed: fine"`},
	"task back": {`hl task back T<n> "<why>" (sends the task back to the one below, with why)`, `hl task back T12 "the test misses the empty list"`},
	"task edit": {`hl task edit T<n> [--assign <agent>] [--owner <agent>] [--title T] [--body B | --body-file PATH] [--priority 1-3] [--estimate N] [--blocked-by T<m>] [--unblock T<m>] [--timeout <span>] [--tag T] [--untag T] [--pr N [--repo owner/name]] [--parent T<m> | --no-parent] [--request T<m>|none] [--line "<text>" (adds the next number) | --line 3="<text>" (changes 3) | --line 3= (drops 3); repeat] [--covers 1,3|none (the parent's lines it carries)]`,
		`hl task edit T12 --blocked-by T13`},
	"task comment": {`hl task comment T<n> add "<text>" [--turn <agent> [--done "<evidence>"] | --turn human [--from <day>] | --later human] [--reply <id>] [--revises <id>] [--attach FILE] [--now]   |   list   |   edit <id> "<text>"   |   delete <id>` +
		` (--turn hands the task to them with this comment, your turn waiting below; --done: their pass closes the task; --from 2026-12-18 or 2026-12-18T14:00: they can act only from then, so it waits in their Later and comes to their turn at 09:00 that day or that time; for an outside wait (a reply, a review) give the day to check again; "@human ..." first is news for the founder, no turn)`,
		`hl task comment T12 add "Ship to beta now, or after the fix? I recommend now." --turn human`},
	"task begin":       {`hl task begin "<title>" --chat <msg> [--why W] [--priority 1-3] [--expects report|decision]`, `hl task begin "Answer the founder" --chat msg_1a2b3c4`}, // local-ref-ok: the usage example
	"task start":       {`hl task start T<n>`, `hl task start T12`},
	"task reopen":      {`hl task reopen T<n> "<why>"`, `hl task reopen T12 "the badge still overlaps on the phone"`},
	"task release":     {`hl task release T<n> "<why>"`, `hl task release T12 "blocked on the founder"`},
	"task wait":        {`hl task wait T<n> (--on <vendor>:<target> | --pr <n> [--repo owner/name]) [--until ci|closed|landed|done] [--then done] [-t <span>] (--until landed --then done: the merge closes the task with its commit)`, `hl task wait T12 --pr 412 --until landed --then done`}, // local-ref-ok
	"task discard":     {`hl task discard T<n> "<why>"   |   hl task discard T<n> T<m> --why "<why>" [--why-each T<m>="<why>"]`, `hl task discard T12 "duplicate of T9"`},
	"task request":     {`hl task request <msg> ["<title>"] [--owner <agent>]`, `hl task request msg_1a2b3c4 "Rework the sidebar"`},
	"task note":        {`hl task note T<n> "<text>"`, `hl task note T12 "the phone needs it too"`},
	"task queue":       {`hl task queue T<n> [T<m> ...]`, `hl task queue T12`},
	"task draft":       {`hl task draft T<n> [T<m> ...]`, `hl task draft T12`},
	"task ok":          {`hl task ok T<n> --comment <id> (on a Ready task you finished: records the founder's approval from their comment)`, `hl task ok T12 --comment 345`}, // local-ref-ok: the usage example
	"task merge":       {`hl task merge T<n> T<m> [...]`, `hl task merge T12 T13`},
	"hook":             {`hl hook <event>`, `hl hook Stop`},
	"propose":          {`hl propose <add|retire|rename|workspace|context|settings|rules|sandbox|secret|schedule|bundle|run|list|withdraw> ...`, `hl propose settings web effort=high --why "its reviews miss bugs"`},
	"propose add":      {`hl propose add <workspace/name> --why "<why>" [--repo PATH (default its workspace's folder)] [--group G (the group of the workspace it joins, made when there is none)] [--model M] [--effort E] [--vendor V]`, `hl propose add shop/sea --repo /code/sea --why "split the storefront work"`},
	"propose retire":   {`hl propose retire <agent> --why "<why>" (refused when applied while a worktree of the agent holds work)`, `hl propose retire old-agent --why "its work moved to new-agent"`},
	"propose rename":   {`hl propose rename <agent> --to <new name> --why "<why>"`, `hl propose rename shop/sea --to ocean --why "clearer name"`},
	"propose context":  {`hl propose context <agent> [--role-file PATH] [--base-file PATH] [--rules-file PATH (its workspace's rules)] --why "<why>"`, `hl propose context shop/sea --role-file role.md --why "its role grew"`},
	"propose schedule": {`hl propose schedule <agent> --cron "<expr>" --message "<text>" [--was "<old cron>" [--was-message "<old text>"]] | --remove --was "<cron>" --why "<why>"`, `hl propose schedule shop/sea --cron "0 9 * * 1" --message "Review last week's open PRs" --why "a weekly review nobody remembers"`},
	"propose settings": {`hl propose settings [<agent>] [<key>=<value>]... [--reset <key>]... [--agent|--workspace|--device|--account <name>] [--comment <id>] --why "<why>" (ask the owner for settings at one scope, none: the team; --reset puts a key back to its default there; --comment names the owner's comment on your task that orders it, which applies it at once when it changes only a model, an effort, context_k, compact_at_task_end, look, icon or tint, and approves this one proposal only: any other setting waits for the owner's decision on the proposal; a secret is asked with hl propose secret)`, `hl propose settings web effort=high --why "its reviews miss bugs"`},
	"propose rules":    {`hl propose rules <workspace|machine> <key>=<value> ... --why "<why>" (kept rules: accounts, agent_cap, tools_deny, mode_max, review_required, summary_required, fold_required, land_by, land_check, handoff_check, screen_check_by, office_arrange, office_hang; an empty value clears one; the founder's OK sets them all)`, `hl propose rules shop land_by=lander land_check="make check" --why "one agent lands"`},
	"propose sandbox":  {`hl propose sandbox <host <name>|command <command>|write <folder>|cert> --why "<why>" (one entry for your sandbox: a host to reach, a command run outside it, a folder to write, or the macOS certificate check Go-built tools need; the founder's OK adds it and keeps the rest)`, `hl propose sandbox host pypi.org --why "the tests install their Python tools"`},
	"propose secret":   {`hl propose secret [NAME]... [--file NAME]... [--runs-only] [--remove NAME]... [--to-runs NAME]... [--to-env NAME]... [--workspace] --why "<why>" (ask the founder to change your secrets: each NAME is added, its value typed in on the card, kept for you, or with --workspace for your workspace; --file NAME is one whose value is a file; --runs-only keeps the added ones for your run proposals only; --remove deletes a kept one; --to-runs and --to-env move a kept one to runs only or to your sessions; a name once per ask; you are told only what was done to which names; one kept for your sessions reaches your next session)`, `hl propose secret OPENAI_API_KEY --remove OLD_KEY --why "the eval script calls the new API"`},
	"propose move":     {`hl propose move <agent> <account> [--model <id>] --why "<why>" (asks the founder to move an agent to another account; refused now what the move would refuse, such as an account that is not logged in or another tool's account with no --model; the founder's approve makes the move: an idle agent moves at once, one mid-turn when its turn ends)`, `hl propose move ui work-2 --why "its account is at its limit"`},
	"propose run":      {`hl propose run "<command>" [--cwd PATH] [--secret NAME]... --why "<why>" (the founder's approve runs it once in a terminal window in PATH, default here; you are told how it ended, with its output: each --secret NAME is one the founder keeps for runs only, in the command's environment as NAME and as NAME_FILE, the path of the file that keeps it: it is in no agent session and is masked in what you are told, but a program running as the same Mac user can read it while the run is going; one not kept yet is refused: ask for it first with hl propose secret NAME --runs-only; a run with secrets runs on the machine that keeps them)`, `hl propose run "tools/upload.sh" --secret ASC_KEY --why "uploads the build"`},
	"propose list":     {`hl propose list [--json] [--all]`, `hl propose list`},
	"propose withdraw": {`hl propose withdraw <proposal id>`, `hl propose withdraw 1a2b3c4d`},
	"init":             {`hl init`, `hl init`},
	"launch":           {launchUsage, `hl launch shop/sea`},
	"device":           {`hl device list (each device: main or not, connected, last connected, the agents on it) | hl device pair [--name N] | hl device join <link> | hl device leave | hl device update <device> | hl device rename <device> "<name>"`, `hl device rename dev_1a2b3c "Studio Mac"`},
	"node":             {`hl node promote (run on one of the owner's machines that joined: it becomes the main computer)`, `hl node promote`},
	"workspace":        {`hl workspace <new|rename|delete|add-folder|remove-folder|move> ... (an agent's change the owner must OK is a card: the call says "Waiting for the owner" and its card)`, `hl workspace new shop --folder ~/code/shop`},
	"workspace new":    {`hl workspace new [<name>] [--folder PATH] (default: this folder's git checkout; no name: the folder's)`, `hl workspace new shop --folder ~/code/shop`},
	"workspace rename": {`hl workspace rename <workspace> <new name>`, `hl workspace rename shop store`},
	"workspace delete": {`hl workspace delete <workspace> [--worktree save|force] (retires its agents, its first agent last; the project folder stays)`, `hl workspace delete shop --worktree save`},
	"dev":              {`hl dev cluster up|down|status [--runners N] [--worktree PATH]`, `hl dev cluster up --runners 2`},
	"dev cluster":      {`hl dev cluster up|down|status [--runners N] [--worktree PATH]`, `hl dev cluster up --runners 2`},
	"office":           {`hl office [show|kinds|history|place|move|turn|remove|hang|unhang|undo] ...   (show and history take --json; a change takes --say "<why>" and --dry-run; the founder adds --workspace w<n>)`, `hl office show`},
	"office place":     {`hl office place <kind> <column>,<row>   (hl office kinds lists the kinds; squares count from 1,1 at the left back corner)`, `hl office place plant 1,4 --say "a plant by the window"`},
	"office move":      {`hl office move <piece> <left|right|back|front> [squares] ...`, `hl office move p3 right 2 back 1`},
	"office turn":      {`hl office turn <piece>   (a quarter clockwise as shown)`, `hl office turn p3`},
	"office hang":      {`hl office hang <https://... | /page | file path> [--at <column>,<row>] [--title "<title>"] | hl office hang <piece> <link|page|file|picture> <ref> [--title "<title>"]   (hangs a site, an app page or a local file in your team's office in Town: a stand is placed for it, near --at or the door, or it goes on the piece you name; when the rules do not let you hang, the owner is asked with a card)`, `hl office hang https://example.com --title "Our site"`},
	"office unhang":    {`hl office unhang <piece> <pin>`, `hl office unhang p7 h2`},
	"group new":        {`hl group new <name> <agent> ... [--say "<why>"]`, `hl group new Core api worker --say "they build the server"`},
	"group move":       {`hl group move <agent> <group>|none [--say "<why>"]   (a group goes with its last agent)`, `hl group move api Core`},
	"group rename":     {`hl group rename <group> <new name> [--say "<why>"]`, `hl group rename Core Server`},
	"group remove":     {`hl group remove <group> [--say "<why>"]   (its agents stay, in no group)`, `hl group remove Core`},
	"group undo":       {`hl group undo <change> [--say "<why>"]   (hl group history numbers the changes)`, `hl group undo 12`},
	"group history":    {`hl group history [--json]`, `hl group history`},
	"office undo":      {`hl office undo <change>   (hl office history numbers the changes)`, `hl office undo 12`},

	"propose workspace": {`hl propose workspace <name> --member <name> ... --repo PATH --why "<why>"`, `hl propose workspace shop --member sea --member shore --repo /code/shop --why "the storefront has its own agents"`},
}

// usageOf is the form and example for args to verb: its subverb's when it has one, else its own.
func usageOf(verb string, args []string) ([2]string, bool) {
	if len(args) > 0 {
		if u, ok := usages[verb+" "+args[0]]; ok {
			return u, true
		}
	}
	u, ok := usages[verb]
	return u, ok
}

// deskUsages are desk's two verbs that change a setting, which usageOf finds under their own names.
var deskUsages = map[string][2]string{
	"desk pin":   {`hl desk pin <desk> <agent|founder>`, `hl desk pin lead-3f9a2c founder`},
	"desk unpin": {`hl desk unpin <desk>`, `hl desk unpin lead-3f9a2c`},
}
