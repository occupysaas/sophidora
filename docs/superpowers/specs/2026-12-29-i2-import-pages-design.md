# I2: Import spaces, pages and history

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

The spaces of a Confluence export arrive with their tree, versions, authors and dates.

```
sophidora import -file EXPORT.zip -owner ada@example.com [-versions 5]
```

It first prints the same report as `check-export`, then imports. The reader is from [I1](2026-12-28-i1-read-export-design.md).

## Running again

| Way | |
|---|---|
| Remember each page, and go on where it stopped | A half-imported space can be seen and changed in between |
| **One transaction for each space** | A space is there whole or not at all. After a failure its work is done again |

`imported_spaces` and `imported_pages` say what came from where, by the ids in the export. A space that is in there is left alone, also if the new export has more.
I3 and I4 use them to find the pages again. One import runs at a time.

## Who can see it

- A new space is private: only the account `-owner` and administrators can see it.
- A page with a restriction for viewing, or one that we don't know, gets the state "view" with an empty list. One for editing gets "edit".
  So opening the space opens none of them. Their owner is `-owner`, not their author, because an owner always has access.
- I4 fills in the people.

## People

Each author becomes a row in `users` without an email address, who isn't active. Nobody can sign in as them, and they can't stand in the way of a real account.
`imported_people` has the key, name and address from the export, and the account that stands for them. I4 can point it to a real one.
Names are public here, so of a name that is an address only the part before the @ is shown.

## Pages

| In the export | Here |
|---|---|
| Version numbers | Kept, so there can be gaps. "The version before" is the one that is there |
| A missing date | That of the version before, or the time of the import |
| No title, more than 255 characters, or one that is taken | "Untitled", shortened, or with a number. The report names the page |
| Old wiki markup | Plain text |
| Text that can't be read, or more than 5 MB | Kept whole as it was written. It can't be edited in the app |
| No home page | An empty one |
| Key of a space that is taken here | That space isn't imported. The others are |

## Speed

A made-up space with 2,000 pages and 20,000 versions of 18 KB took 59 seconds and 74 MB of memory, on one computer with 20 processors.
Most of it is turning texts into documents, which uses up to eight processors.

## Left to others

- Files and comments: I3. People, permissions and who may see restricted pages: I4. A page in the app for all this: I6.
- Trying it with a real export: I7.
