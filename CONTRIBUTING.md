# Contributing to Sophidora

Thanks for your interest in Sophidora. This guide covers how to propose changes
and what every contribution must agree to.

## Before you start

1. **Read [CLEAN_ROOM.md](CLEAN_ROOM.md).** It says which sources you may use
   and who may observe Confluence. Every contribution must follow it.
2. **Claim the work.** Pick a free item from the
   [roadmap](docs/paths/README.md#free-items) and comment `claiming` on its
   issue. Wait for the maintainer to add `claimed`. For a bug, comment on its
   issue.
3. **Agree on anything else first.** Open an issue before starting something
   substantial that isn't on the roadmap. Items for
   [after 0.1.0](docs/after-0.1.0.md) take votes, but can't be claimed yet.

Report security problems in private, as [SECURITY.md](SECURITY.md) describes.

## Clean-room rules in short

[CLEAN_ROOM.md](CLEAN_ROOM.md) is the policy. These are the parts that are
easiest to get wrong:

- **Use only the permitted sources.** Ask the maintainer before using another.
- **Don't copy the Confluence API description.** It names no licence, so neither
  its file nor its text can enter this repository, and no code may be generated
  from it. Read the public reference, then write the contract by hand.
- **Read XWiki's guide to the export format, not XWiki's code.** Name the guide
  where it informed the work.
- **Don't test against Confluence** unless the maintainer has authorized you.
  Only the maintainer's own account may be used.
- **Never inspect or copy** Atlassian's software, interface code, styles, icons,
  images, documentation or product text.
- **Never contribute confidential knowledge,** for example from an NDA or from
  employment at Atlassian.
- **Name the public source** of every API operation. When the sources leave a
  behavior open, choose one and record it in `docs/compat/decisions.md`.
- **Record the commit** when you take code from Gidora or another OccupySaaS
  project.
- **Give your agents the same rules.** You are responsible for what they read
  and write.

By opening a pull request, you confirm that your contribution was produced
under this policy.

## Rules

- **One roadmap item or one bug per pull request.** If an item seems to need
  more, raise it on its issue rather than widening it.
- **Tests are required.** New behavior comes with a test that fails without it.
  Anything with access checks is also tested with someone who isn't allowed.
- **The full test suite runs in GitHub Actions.** Running a few tests locally is
  fine. Keep each test job under 15 minutes.
- **No required test measures time.** Performance tests are optional and
  started by hand.
- **A fix in shared code reaches the sibling projects.** [NOTICE](NOTICE) says
  what came from where. When you fix a bug or security problem in that code,
  check whether Gidora and Servidora have it too, and say so in the pull
  request.
- **Never drop content.** Whatever the editor or importer doesn't know is kept,
  shown as a labelled placeholder and listed in the import report.
- **Interface text is translatable,** and every page works with a keyboard.
- **Interface work follows the
  [UI/UX guidelines](docs/agents.md#uiux-guidelines).**
- **Never edit a migration that has merged.** A new one takes its number when
  its branch merges: the next one after the latest on `main`.
- **Dependencies** follow the licence rules in
  [CLEAN_ROOM.md](CLEAN_ROOM.md#dependencies).
- **No secrets or real data** in code, issues or logs. That includes a
  customer's exported spaces. Write every issue as if it were public.

## Working on an item

1. Read its brief in [docs/paths](docs/paths/README.md).
2. **Spec:** settle the brief's open decisions in `docs/superpowers/specs/`, and
   get the maintainer's approval.
3. **Plan:** write the steps in `docs/superpowers/plans/`, and get the
   maintainer's approval before building.
4. **Build** on a branch in your fork, named after the brief, for example
   `p1-spaces`.
5. **Open a pull request** against `main` that says `Closes #<issue>`. Say how
   the change follows [CLEAN_ROOM.md](CLEAN_ROOM.md), and name the public source
   of any compatible behavior.

The maintainer merges when CI is green. If you stop before then, comment
`released` on the issue and say where the work stands.

Most of Sophidora is built with AI coding agents.
[Working with agents](docs/agents.md) suggests who does what and has prompts for
building and reviewing. Whichever tools you use, the model that built a change
shouldn't be the one that reviews it.

## Changing the API

`api/openapi.json` lists every operation. It is written by hand.

1. **To build a planned operation,** add its route and remove its `x-planned`.
2. **To add one,** describe it there in your own words. One under `/wiki/api/v2` needs an `x-source` with its public page.
3. Run `cd api && npm ci && npm run generate` for the Go and TypeScript types.
4. Add a handler in `web/mock/handlers.ts` and an example in `web/mock/server.test.ts`. Type checking fails until both exist.

`npm run dev:mock` in `web/` runs the interface on made-up data, without a server.

## Licence and sign-off

Sophidora is licensed under the
[Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0), and
contributions are accepted under the same terms.

Sign off every commit to certify the
[Developer Certificate of Origin 1.1](https://developercertificate.org/): that
you wrote the change, or otherwise have the right to submit it.

```bash
git commit -s -m "your message"
```

Use your real name and an email address you control. To sign off commits you've
already made, run `git rebase --signoff main`.
