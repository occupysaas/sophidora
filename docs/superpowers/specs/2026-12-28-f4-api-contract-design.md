# F4: API contract and mock server

Status: built (2026-12-28). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

One file, `api/openapi.json`, says what the server answers. Go and TypeScript types and a mock server come from it, so
the interface of an item can be built before or beside its server part.

## Approaches

- **Generate it from Atlassian's description,** as Gidora does for Jira. Not allowed: this one names no licence.
- **Write Go types and generate the contract.** Then nothing exists before the server part.
- **Write the contract by hand (chosen).** Our own words and names, and only what 0.1.0 needs.

## What is in it

- **30 of Confluence's operations** on spaces, pages, their tree, versions, files, comments and people. `x-source` names the public page of each.
- **15 of our own** for what v2 lacks: changing a space, the sidebar's tree, page documents, moving, copying, drafts, restoring, upload, download, search
  and finding people.
- **`x-planned` names the item that builds an operation.** That item adds the route and removes the mark. A test fails if either is forgotten.

Left to their items, because their open decisions shape them: permissions (A1), restrictions (A2), comments as documents (E4), links and mentions (E5),
notifications (N1), Gidora (G1) and imports (I6). Labels, content properties, likes, blog posts and tasks are C1's.

## Body formats

Only `storage`, in both directions. `atlas_doc_format`, `wiki` and `view` get 400, so that no program believes that its text was saved.
Our own interface reads and writes documents at `/api/sophidora/1/pages/{id}/document` and never sees storage format.

`atlas_doc_format` needs the reference of Atlassian's document format, which [CLEAN_ROOM.md](../../../CLEAN_ROOM.md) doesn't list.
**The maintainer decides** whether to add it. Until then it is a [known gap](../../known-gaps.md).

## Mock server

`npm run dev:mock` in `web/` answers the whole contract from the made-up wiki of a bicycle shop, in memory. It refuses requests that the
contract doesn't allow. It is no copy of the server: it doesn't check permissions, and storage format is kept as one unknown block.

## Checks

- Each operation is called once in the mock, and its answer is compared with the contract. A new operation doesn't compile without a handler and an example.
- CI generates the types again and fails if they differ.
- A test compares the server's routes with the operations that aren't planned.
