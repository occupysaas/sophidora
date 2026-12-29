# R1: Releases, upgrade and backup

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

The maintainer can publish a version that others can check, and nobody loses anything when
they upgrade or restore a backup.

## Releases

Copied from Gidora, and described in [RELEASING.md](../../../RELEASING.md). A tag runs all of CI and
builds programs for six platforms. After the maintainer's approval the image and the release are
published, with signed proofs that this workflow built them.

New here: the workflow stops at the start if the environment `production` has no required
reviewers. Otherwise a tag alone would publish.

Changed later the same day, to be like Servidora and SalesCompel: a push to the branch `release`
starts it, not the tag. So a commit without a tag can be tried out.

## Upgrade and backup

`scripts/smoke-upgrade.sh` starts an older version and fills it with people, a group, a hidden space,
pages with versions, a restricted one, a draft, a file, comments, labels and links. Then it

1. keeps 88 answers for each of three people,
2. makes a backup, upgrades, and compares the answers, with the sessions from before,
3. deletes everything, restores the backup as the README says, and compares again.

There is no release yet, so CI starts from the commit before. That finds a migration that breaks
existing data. Each release joins the list once it is out.

## Not included

- Files in a bucket are backed up separately. Nothing checks yet that a restored database and a
  bucket fit together. It is a [known gap](../../known-gaps.md).
- Hosting.
