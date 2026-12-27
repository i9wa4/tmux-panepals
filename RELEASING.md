# Releasing

## 1. Release steps

Release and skill-publish commands require an explicit release request from the
user at the time of execution. Do not infer release intent from PR work, skill
validation, Waza readiness, or review follow-up. In those cases, stop at normal
branch publication plus validation commands such as `nix run '.#skill-check'`
or `gh skill publish skills --dry-run`.

1. After the reviewed changes land on `main`, start with a clean working tree.

   ```sh
   git switch main
   git pull --ff-only origin main
   git status --short --branch
   git log -1 --oneline
   ```

   Continue only if HEAD is the reviewed commit on origin/main, CI passed,
   and there are no local changes.

2. Run local pre-release checks:

   ```bash
   nix flake check
   nix build
   nix run '.#skill-check'
   nix develop '.#cd' --command goreleaser check
   ```

3. Check for local changes after the checks.

   ```sh
   git status --short
   ```

   If the output is empty, replace `vX.Y.Z` with the requested version.
   Push only if tag creation succeeds.

   ```sh
   git tag vX.Y.Z
   git push --no-follow-tags origin refs/tags/vX.Y.Z
   ```

   If the push fails, check the remote tag and workflow run before retrying.
   Never move or delete a published tag.

4. GitHub Actions validates the skills with `nix run '.#skill-check'`

5. GoReleaser creates the GitHub Release and uploads binary archives and
   checksums

Do not run `gh skill publish --tag` from the tag-push workflow. That command
owns tag and release creation, so it fails when the pushed release tag already
exists. The tag-push release path validates the canonical
`skills/*/SKILL.md` entries with `gh skill publish skills --dry-run`;
the published Git tag and GitHub Release are
enough for `gh skill install` to resolve versions.

## 2. Version behavior

- Tag must match `v[0-9]*` pattern (e.g., v0.2.0, v1.0.0)
- Local builds: show `git-abc1234` (commit hash) - Nix limitation
- GitHub Nix builds: show `vX.Y.Z` (semantic version) via `self.ref`
- GitHub GoReleaser builds: show `vX.Y.Z` via `{{.Tag}}` ldflag

## 3. Tag ruleset

The active [release-tags](https://github.com/i9wa4/tmux-panepals/rules/15878339)
ruleset protects `refs/tags/v*`. It allows new tags and keeps published tags
immutable.

- `Restrict creations`: disabled
- `Restrict updates`: enabled
- `Restrict deletions`: enabled
- `Block force pushes`: enabled

If GitHub rejects a new tag with `GH013` and `creations being restricted`,
check the rulesets linked in the error. Once creation is allowed, verify the
local tag still points to the reviewed commit and retry only the push in
step 3.

## 4. Manual release trigger

The release workflow can be run manually from the
[Actions tab](https://github.com/i9wa4/tmux-panepals/actions/workflows/release.yml).
Select the existing release tag. Branch runs skip publication. Tag runs
validate skills and run GoReleaser.

## 5. Verify release

Check [Releases page](https://github.com/i9wa4/tmux-panepals/releases) for
completion. A successful release has:

- skills validated by `nix run '.#skill-check'`
- GoReleaser archives for darwin/linux amd64/arm64
- `checksums.txt`

After release, confirm install discovery works:

```bash
gh skill preview i9wa4/tmux-panepals panepals-send-message@vX.Y.Z
```

For the latest stable release, the workflow opens a draft PR updating
`nix/prebuilt-release.json` on main. Compare each digest with `checksums.txt`
and run `nix run '.#prebuilt' -- version` before merging. If PR creation is
disabled, open the PR from the generated `automation/prebuilt-vX.Y.Z` branch.
The release tag itself predates these pins.
