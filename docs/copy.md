# Copy: the words people read

Every string in the PC and phone apps is read by a busy person. The rules below apply to it, whether the app writes it or the
daemon sends it for the app to show.

1. **No sentences on screen.** A state is a word or a short label, a next step is the button itself, a detail is a short bullet.
   Layout, icons and position carry the meaning; words only where they cannot. "Paused · device busy" with a **Start now**
   button, not "Waiting: the computer is busy right now. It starts by itself when it calms down, or Start now." A string that
   names a problem and shows no next step is unfinished.
2. **Cut what the layout already says.** Drop the clause that repeats the title, the icon or the state word beside it. Lint
   fails a string that ends with a period or runs past six words, wherever it is written (JSX, props, constants, toasts,
   return values, .ts files) in the web app, the desktop shell and the shared packages; a line that truly needs one (text
   written for an agent, Claude Code's own words) carries `copy-ok` in a comment.
   Strings that already were sentences are listed in `packages/config/eslint/copy-baseline.json`, which only shrinks: fix the
   string and delete its line.
3. **Plain words.** No hook names, state codes or internal nouns (`UserPromptSubmit`, `apply_failed`, `PARKED`, rpc, gate,
   tick, verb). Write numbers as people use them: "2.8 per core", not "load 2.84 per core, limit 1.50".
4. **No raw machinery in front of the person.** No file paths, ids (a task is "T612 · title", never an id alone), error
   codes, stack lines or command lines. A command goes behind a "Copy command" button, never into running text. A raw
   error from below is cut to its first sentence and goes behind "Details".
5. **No contradictions.** The headline and the detail must agree. Never "Not applied: the change is applied". If the
   detail comes from somewhere else, the app checks it fits the headline or leaves it out.
6. **No filler.** No "Please note", "Successfully", "Oops", "Something went wrong", "Are you sure?". Say what will
   happen instead: "Delete T612 · comments go too"
7. **One word for one thing, everywhere.** Use these words and only these:

   | Word                 | Means                                                                       | Not                                         |
   | -------------------- | --------------------------------------------------------------------------- | ------------------------------------------- |
   | Working              | the agent is mid-turn                                                       | running, active, busy                       |
   | Your turn            | it waits for your answer; "Ready" when it is finished work to Approve       | needs you, waiting for you, waiting on you  |
   | Paused               | Handline holds it back on purpose (a usage wall, a restart, a paused start) | held, on hold                               |
   | Waiting on           | it waits on another task or agent                                           | blocked, queued, parked                     |
   | Stopped              | it hit a fault and needs a look                                             | needs attention, stuck, failed              |
   | Idle                 | on, with nothing to do                                                      | on, resting, finished its turn              |
   | Asleep               | its prompt cache has ended, session closed or not; the next reply is slower | sleeping, parked                            |
   | device               | a computer in the cluster; "this Mac" marks only the one in front           | machine, computer                           |
   | Main                 | the device that holds the board; "the main computer" in a sentence          | master, main device                         |
   | workspace            | a team of agents and its folder; "office" only in Town's picture            | team, project, office board                 |
   | group                | a named set of a workspace's agents in the agent list                       | team                                        |
   | Approve / Send back  | the answer to finished work                                                 | OK, merge                                   |
   | Allow / Deny         | the answer to a permission or a proposal                                    | Run, Yes                                    |
   | You                  | the person looking at the screen                                            | founder                                     |
   | Handline service     | what runs the agents, where a person must hear of it                        | daemon                                      |
   | assigned to          | the agent that does the task (the wire's `owner`)                           | owner, owned by                             |
   | asked by             | who opened the task                                                         | requester, creator                          |
   | Connect              | link a browser or phone to this Mac                                         | pair                                        |
   | Remove               | take a device out of the cluster                                            | revoke                                      |
   | Changes              | what an agent's work changed; the branch name only on hover                 | diff, the branch name                       |
   | Merged / Merged by   | work that reached the main line, and who puts it there                      | landed, land by                             |
   | Get from a link      | start a workspace from a repository's address                               | clone                                       |
   | Conversation summarized | the agent's conversation was summarized to free room                        | compacted, context compacted                |
   | Run a command        | what an agent asks when it asks for a tool, in a verb                       | Permission: Bash, the tool's name           |
   | Custom times         | a schedule no short sentence says; its next times follow                    | the cron pattern                            |
   | list prices          | what usage would cost at the vendor's own prices                            | API prices                                  |
   | From its next start  | when a change takes effect for an agent                                     | next session, next fresh start              |

   The IDE and Town name an agent's state from one table (`ACTIVITY_WORD` in `apps/web/src/layout/agentList.ts`). The copy
   lint fails the old words (`BANNED` in `packages/config/eslint/copy.js`).

   A person's action that failed is not a state: say "Couldn't <verb>: <why>" ("Couldn't start handline.pc: …"), or "Not
   applied: <why>" for a change.

8. **Buttons are verbs that say the result:** "Start now", "Approve", "Open terminal". Not "OK", "Submit", "Yes".

Reviewers and the auditor check each changed string against this page.
