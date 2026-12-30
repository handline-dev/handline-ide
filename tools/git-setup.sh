#!/usr/bin/env bash
# package.json prepare: the repo's hooks and the merge drivers .gitattributes names, in the clone's shared config so every
# worktree has them. An agent's worktree has its own core.hooksPath (the runner's hooks), which runs the shared one's hook first;
# written per worktree, ours would be replaced by it and never run. A git run where tools/merge-structural.sh is missing (a checkout from before it) gets git's own line merge.
git config core.hooksPath tools/githooks 2>/dev/null
git config merge.generated.name "generated file: a line merge, else keep ours; the post-rewrite hook makes it again" || exit 0
git config merge.generated.driver 'git merge-file -q -p %A %O %B >%A.merged && mv %A.merged %A; rm -f %A.merged; exit 0'
git config merge.structural.name "structural merge (tools/merge-structural.sh)"
git config merge.structural.driver 'if [ -x tools/merge-structural.sh ]; then exec tools/merge-structural.sh %O %A %B %L %P %S %X %Y; fi; exec git merge-file --marker-size=%L -L %X -L %S -L %Y %A %O %B'
exit 0
