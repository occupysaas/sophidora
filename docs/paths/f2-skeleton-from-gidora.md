# F2: Server and app skeleton from Gidora

Issue: [#2](https://github.com/occupysaas/sophidora/issues/2)

- **Area:** Foundation
- **Size:** Large
- **Needs:** [F1](f1-source-policy.md)
- **For 0.1.0:** yes
- **Unblocks:** [F4](f4-api-contract.md), [R1](r1-release-pipeline.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Copy Gidora's server start, store and migrations, accounts, single sign-on, email, files, app shell, interface components, languages and CI at one recorded commit.
- Remove everything about issues, boards, sprints and workflows.
- Start, sign in and see an empty app in Docker Compose.

## Out of scope

- Product features.
- A shared library between the two repositories.

## Code areas

- `cmd/sophidora`
- internal/server, internal/store, internal/auth, internal/mail
- `web/`
- `.github/workflows/`

## Decisions needed

- Which Gidora packages come across, and which wait for the item that needs them.
- How a fix in shared code reaches both repositories.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-f2-skeleton-from-gidora-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-f2-skeleton-from-gidora.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `f2-skeleton-from-gidora`. The pull request says `Closes #2`.
