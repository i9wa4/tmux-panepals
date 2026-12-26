# Worktrees

Choose an issue before implementation where the repository workflow requires
one. Read its title, body and relevant discussion. For a new Issue branch,
compose a short English slug describing the intended change:
`issue-<number>-<slug>`, lowercase kebab case, at most five words and 50
characters, using letters, digits and hyphens and preferably starting with a
verb. Follow an explicit user-given slug or the repository's branch-name
convention. Reuse an already verified matching branch without renaming it. A
bare number is an exceptional fallback when a meaningful valid slug cannot be
formed; state that limit.

Check the repository root and the intended worktree path. `<repo-root>` is the
main clone: the parent of `git rev-parse --path-format=absolute
--git-common-dir`, never another worktree. Create new worktrees directly under
`<repo-root>/.worktrees/`, named `issue-<number>-<slug>` for Issue work and
`pr-<number>-<safe-head-branch-label>` for PR work. That is the only layout:
never nest a worktree inside another, and never use a temp directory, scratch
folder, state folder or sibling directory. A branch that later gets an Issue or
PR keeps its name and path; the naming applies from the next new work. If the
route and the target path conflict, report the conflict for a decision instead
of changing the path. Verify path, branch, upstream, cleanliness and exact
revision before reuse. Fetch the intended source, choose the Git base
deliberately, and create or reuse a linked worktree with native `git` and `gh`.
Keep the caller's checkout and native pane intact. Follow the repository's setup
and trust instructions; no worktree operation automatically starts tmux sessions
or resident agents.

If the trusted main checkout has a `.envrc` and the linked worktree does not,
copy it from that checkout to the worktree root before checks or commits. Keep
an existing worktree `.envrc` intact and review any difference explicitly.
If the worktree still has no `.envrc` and the repository documents direnv with
Nix flakes, check its setup instructions and create one if needed. Review the
`.envrc` you will use and the files it loads before following the repository's
normal steps to explicitly approve and load it through direnv. If you use no
`.envrc`, follow the repository's normal setup. When you load an environment,
set up and run the repository's ordinary Git hooks in that environment. If a
Nix devShell installs Git hooks through its `shellHook`, use the documented
devShell. Keep local environment files and generated hook configuration out of
the commit unless the repository explicitly tracks them.

For PR review, resolve the PR's repository and number, actual head repository,
owner, branch and exact head/base revisions before checkout. Use the existing PR
head; do not rename it by the Issue naming rule. Fetch from the
actual head repository, including forks, and verify the source remote URL and
upstream. A matching branch name or remote label alone proves no ownership.
Avoid repointing an unrelated remote or branch when labels collide.

Create a review checkout from an absolute target below the verified repository
root, with `$name` the `issue-` or `pr-` name above (an issue branch uses
`-b <branch>` instead of `--detach`):

```sh
mkdir -p "$repo_root/.worktrees"
git -C "$repo_root" worktree add --detach "$repo_root/.worktrees/$name" "$revision"
```

Ignore `.worktrees/` locally, for example in `.git/info/exclude` or a global
excludes file, when the repository does not already ignore it.

Reuse an exact clean review checkout. Fast forward a verified matching clean
branch only when it is behind the intended head. Do not reset an ahead or
divergent branch, overwrite dirty work, or silently review another revision.
Keep separate PR identities and results for separate requests. Recheck fetched
head/base before review and give the reviewer those exact revisions and checkout
path.
