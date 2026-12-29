# P1: Spaces

Status: built (2026-12-28). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

People and programs can create, list, open, change and archive spaces, so that P2 has a place for pages.

## Keys

- **New keys** have 1 to 255 letters (A to Z) and digits, as the [public documentation](https://confluence.atlassian.com/doc/space-keys-829076188.html) says.
  They keep the capitals they were typed with and can't be changed.
- **Capitals don't tell keys apart.** The same page opens a space with a key in capitals by an address in small letters. So `work` finds `WORK`, and
  a second space can't be called `Work`.
- **Imported keys** can have other characters, because a personal space has a username as its key. The table takes anything of up to 255 characters
  without a slash or control character. Only the API is strict.

## Who can do what

| | Everyone who is signed in | Owner | Administrator |
|---|---|---|---|
| See and create | yes | yes | yes |
| Change, archive, bring back, give to someone else | no | yes | yes |

A1 replaces this. Until then a request for a private space gets 400: everyone would see it.

## Home page

A space's home page is a page, and pages come with P2. Until then `homepageId` is null and setting it gets 400.
**P2 has to** give every space a home page, also those that exist by then, and build the operation's `homepageId`.

## Lists

A part of a list starts after the last item of the part before, not at a position. So nothing is skipped or repeated when spaces are added meanwhile.
The cursor holds that item and the sort order. `internal/httpapi/query.go` does this for every later list. It also refuses parameters that an operation doesn't know.

## In the app

- **Spaces** lists 50 at a time by name, with tabs for current and archived ones.
- **A space has a page of its own,** not a large dialog. It is a place with an address that people send each other, and P2 puts its tree beside it.
- **Creating and changing** open a small dialog. It suggests a key from the name. The owner is chosen by name.

## People

Two operations are built here because owners need them. `users-bulk` also names people who have left. It shows email addresses only to administrators and to the person themselves.
`people` finds those with an active account.

## Checks

Server tests for each rule above, and for every sort order read both whole and two at a time. Browser tests on a desktop and a phone, in three languages.
