# C1: The rest of the compatible API

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

Programs that publish, sync or search pages in Confluence work here with another address.

## Which operations

We have no customer's programs to look at, so the choice follows what such a program does: find a page,
write it, add its files and labels, and remember what it did. The first two were there.

| | New |
|---|---|
| Labels | `GET /pages/{id}/labels`, `/labels`, `/labels/{id}/pages`. Version 1 adds and removes them. |
| Files | `GET /attachments` and the versions of a file. Version 1 adds them, sends new versions and leads to the contents. |
| Properties of pages | All five operations of version 2 |
| Pages | `GET /pages/{id}/descendants` |
| Search | Version 1, with [the query language](../../search-queries.md) |
| People | `GET /user/current` in version 1 |

Version 1 (`/wiki/rest/api`) is only there where version 2 can't do it. Its deprecated operations aren't.

## How it works

- Each operation is in the package that has the same for our own app, and uses the same rules for rights.
- A label's number comes from its name, so there still is no list of all labels.
- Errors of version 1 look as its introduction says. Those of version 2, where it says nothing, stay ours.
- A parameter that we don't support is refused. `expand` only takes what is always there.
- The header `X-Atlassian-Token` isn't needed. The server refuses requests from other sites by itself.

## Limits

100 properties for each page, with up to 64 KiB each. A search gives up to 100 results at a time.

## Tests

On the server: each operation, in parts and with wrong input, pages that someone can't see, and each right
in turn for all that belong to a page. The mock answers each as the contract says.
