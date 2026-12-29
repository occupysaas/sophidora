# Releasing Sophidora

Only the maintainer releases. Pushing a tagged commit to the branch `release` starts
the `release` workflow, which tests and builds everything and then **waits for the
maintainer's approval**. Nothing is public before that. After it, the image and the
release are public at once. Pushing a tag alone starts nothing.

## Steps

1. **Choose the version.** `0.2.0` for new features, `0.2.1` for fixes only,
   and `0.2.0-rc.1` to try things out. Give it a part in `CHANGELOG.md` through
   a pull request, headed `## 0.2.0`. That becomes the start of the release's
   text; `./scripts/release-text.sh 0.2.0 occupysaas/sophidora` shows all of it.
2. **Tag the merged commit,** push the tag, then move `release` to it:

   ```bash
   git switch main && git pull --ff-only
   git tag -a v0.2.0 -m "Sophidora 0.2.0"
   git push origin refs/tags/v0.2.0
   git push origin 'v0.2.0^{commit}:refs/heads/release'
   ```

   The workflow runs all of CI and builds the archives. Then it stops at
   **approve**, and GitHub sends the maintainer a message.
3. **Check the text and the archives** if you like. The run's page has the text of
   the release, and the archives as the artifact `release`, for 7 days. `./sophidora version` prints the version.
4. **Approve.** On the run's page choose **Review deployments**, tick
   `production`, then **Approve and deploy**. The workflow pushes the image
   `ghcr.io/occupysaas/sophidora:0.2.0` and publishes the release. Choose
   **Reject** to stop, and nothing is published.
5. **Look at the release.** It has six archives and `SHA256SUMS`, and a version
   with `-rc` is marked as a pre-release. This prints the version:

   ```bash
   docker run --rm ghcr.io/occupysaas/sophidora:0.2.0 version
   ```

## Dry run

Push a commit of `main` that has no version tag:

```bash
git push origin main:refs/heads/release
```

Everything is tested and built, and nothing is published. The next release needs a
later commit, because a push without anything new starts no run.

## Patches of an older version

When `main` has moved on, make the branch `release-0.2` from the tag `v0.2.0`. Add
the fix and its part in the changelog, tag it `v0.2.1`, and push the tag, then the
branch. Bring the fix to `main`, too.

## After a release

Add it to the job `upgrade` in `.github/workflows/ci.yml`, which today starts from the
commit before: `./scripts/smoke-upgrade.sh 0.2.0` upgrades that release. Every
release that the README says can be upgraded stays in the list.

## Version numbers

- `0.2.0-rc.1`, `-rc.2` and so on are previews of 0.2.0. GitHub marks them as
  pre-releases, and they get no fixes of their own.
- There is no image `latest`, so nobody gets a new version without choosing it.
- A published version is never replaced.

## If something is wrong

- **The workflow failed by chance,** such as a lost connection: run the failed
  jobs again. If it says that a release exists already, look at that release
  first.
- **Before approving:** reject, and fix the problem on `main`. Delete the tag if
  nobody can have fetched it, and tag again. Otherwise use the next version.

  ```bash
  git push origin --delete v0.2.0
  git tag -d v0.2.0
  ```

- **After approving:** never replace a version, because someone may have it
  already. Say what is wrong in its release text, and release a new version.

## Who can release

These are in the settings of the repository on GitHub:

- **Environment** `production`: it names the people who can approve, and allows only
  the branches `release` and `release-*`. Without its **Required reviewers** the
  workflow refuses to release, because it wouldn't wait for anyone.
- **Ruleset** "Protect Release" for the same branches: only the maintainer can
  create, change or delete them.

## Trying the build on your computer

This needs GNU tar, and changes nothing on GitHub:

```bash
./scripts/build-release.sh 0.2.0-test /tmp/sophidora-release
./scripts/smoke-compose.sh   # the image and compose.yaml, needs Docker
```
