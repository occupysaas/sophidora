# Releasing Sophidora

Only the maintainer releases. A tag starts the `release` workflow, which tests
and builds everything and then **waits for the maintainer's approval**. Nothing
is public before that. After it, the image and the release are public at once.

## Steps

1. **Choose the version.** `0.2.0` for new features, `0.2.1` for fixes only,
   and `0.2.0-rc.1` to try things out. Give it a part in `CHANGELOG.md` through
   a pull request, headed `## 0.2.0`. That becomes the start of the release's
   text; `./scripts/release-text.sh 0.2.0 occupysaas/sophidora` shows all of it.
2. **Tag the merged commit** and push the tag:

   ```bash
   git switch main && git pull
   git tag -a v0.2.0 -m "Sophidora 0.2.0"
   git push origin v0.2.0
   ```

   The workflow runs all of CI and builds the archives. Then it stops at
   **approve**, and GitHub sends the maintainer a message.
3. **Check the archives** if you like. The run's page has them as the artifact
   `release`, for 7 days. `./sophidora version` prints the version.
4. **Approve.** On the run's page choose **Review deployments**, tick
   `production`, then **Approve and deploy**. The workflow pushes the image
   `ghcr.io/occupysaas/sophidora:0.2.0` and publishes the release. Choose
   **Reject** to stop, and nothing is published.
5. **Look at the release.** It has six archives and `SHA256SUMS`, and a version
   with `-rc` is marked as a pre-release. This prints the version:

   ```bash
   docker run --rm ghcr.io/occupysaas/sophidora:0.2.0 version
   ```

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
- **Before approving:** reject, delete the tag, fix the problem on `main`, and
  tag again.

  ```bash
  git push origin --delete v0.2.0
  git tag -d v0.2.0
  ```

- **After approving:** never replace a version, because someone may have it
  already. Say what is wrong in its release text, and release a new version.

## Who can approve

The `production` environment, under **Settings > Environments**, names the
people who can approve, and allows only tags that start with `v`. Without its
**Required reviewers** the workflow stops at the start, because it wouldn't wait
for anyone.

## Trying the build without a tag

This needs GNU tar, and changes nothing on GitHub:

```bash
./scripts/build-release.sh 0.2.0-test /tmp/sophidora-release
./scripts/smoke-compose.sh   # the image and compose.yaml, needs Docker
```
