# R3: The first release

Status: the maintainer agreed to a preview first (2026-12-29). This page is both spec and plan.

## Goal

Everything for a first preview, 0.1.0-rc.1, is in place, so that the maintainer only has to approve it.
0.1.0 follows once the preview has been tried.

## Decisions

- **A preview comes first.** A dry run stops before anything is published, so only a preview shows that
  the image, the signed proofs and the release arrive as they should.
- **An export of self-hosted Confluence doesn't hold up the release.** Nobody has one that we may use. The
  notes, the guide and the known gaps say that it was never tried, and
  [an issue](https://github.com/occupysaas/sophidora/issues/89) asks for help.
- **The team's own docs don't have to move first.** They can move to the preview, which then is a part of
  trying it out.

## Steps

1. The part of the changelog, a quickstart, and the status in the README.
2. Try the quickstart from an empty folder.
3. Tag `v0.1.0-rc.1` on `main`, and push it to `release`, as [Releasing](../../../RELEASING.md) says.
4. The maintainer approves. Then check the release, the image and the proofs, make the image public, and
   add the version to the job `upgrade` in CI.
5. The entry on the website, which is in another repository.
6. 0.1.0, once the preview has been tried.
