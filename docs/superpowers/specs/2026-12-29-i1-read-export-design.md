# I1: Read a space export and report

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

Before anyone moves, they can see what of their Confluence space would arrive in Sophidora, and what would not. I2 then imports with the same reader.

```
sophidora check-export -file EXPORT.zip
```

It needs no database and changes nothing. The report is in English, like the other commands.

## Source

[XWiki's guide to the format](https://www.xwiki.org/xwiki/bin/view/documentation/extensions/admin/confluence/xml-format/) (Creative Commons Attribution),
in our own words in [the observations](../../compat/observations/2026-12-29-xml-export.md). XWiki's code was not read. All test files are made up.

## Approach

`entities.xml` has every object in no useful order, so nothing can be put together before the end of the file.

| Way | |
|---|---|
| Keep everything in memory | Simple. A large space needs many GB |
| Read into tables of PostgreSQL | Little memory, but the check would need a database |
| **Keep the structure in memory, and the texts in a temporary file** | Little memory, no database. Needs as much disk as the texts have |

A made-up export with 1.2 GB of XML and 60,000 versions of pages took 93 MB of memory and 54 seconds.
The temporary file has no name once it is open, so nothing stays behind if the program is stopped.

One value of the file may have at most 100 MB, because the XML reader keeps it in memory. Nothing else has a limit.

## Repairs

| In the file | What happens |
|---|---|
| Only a parent names its child, or only a page its old version, comment or file | Both directions are used |
| A parent that isn't there, or pages below each other | The page goes to the top of the space |
| A version number that is there twice | The versions are put in order by date and get new numbers |
| Characters that XML can't have | Removed. Bytes that aren't UTF-8 become U+FFFD |
| Other spaces than the exported one | Left out |
| Drafts and pages in the trash | Left out |
| The end of CDATA inside a text, written as `]] >` | Turned back where CDATA ends. Elsewhere it can be code, and stays |

The report counts each of these, with up to five titles.

## The report

- Pages in each space, old versions, files, comments, permissions, and pages that only some people may see or edit.
- People who wrote pages, and how many have no email address. Addresses themselves aren't shown.
- Macros and unknown content by name, from the newest version of each page, read with the converter that an import uses.
- Objects that aren't read, by the name that Confluence uses. Login tokens are among them: they are counted, never kept.

Titles and names are quoted, so that a file can't send commands to the terminal.

## Left to others

- Writing to the database: I2. It also decides which people become accounts.
- Blog posts are only counted. Pages in the old wiki markup arrive as plain text.
