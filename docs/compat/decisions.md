# Decisions

What we chose where the sources leave it open, or where the choice shapes the product. Newest last.

| # | Date | Item | Decision | Why |
|---|---|---|---|---|
| 1 | 2026-12-28 | F2 | The skeleton is copied from Servidora, which had already trimmed Gidora's. | It is Gidora's code, reviewed and tested, without the issue tracker. [Design](../superpowers/specs/2026-12-28-f2-skeleton-from-gidora-design.md) |
| 2 | 2026-12-28 | F2 | No shared library. A fix in shared code is checked against the sibling projects by hand. | Three young projects change too fast to agree on one. NOTICE records the commits. |
| 3 | 2026-12-28 | F2 | Our own API is under `/api/sophidora/1`. Unknown paths under `/wiki/api` and `/wiki/rest` answer 404 in JSON, never with the web app. | Confluence Cloud's public reference puts its API under `/wiki`. A program must not take a page for an answer. |
| 4 | 2026-12-28 | F3 | Pages are stored as Gidora's document (JSON). Storage format is made from it. | The editor works with it today, and samples come back unchanged. [Study](../superpowers/specs/2026-12-28-f3-page-format-study-design.md) |
| 5 | 2026-12-28 | F3 | Every macro is stored in the same way, known or not. Only how it is shown depends on its name. | Supporting one more macro needs no migration, and the words in an unknown one can still be read and searched. |
| 6 | 2026-12-28 | F3 | Each conversion is written back and compared. What comes back different is kept as it was written. | A gap in the converter then shows as a placeholder, never as a loss. |
| 7 | 2026-12-28 | F4 | The contract is written by hand and lists planned operations with `x-planned`. | Atlassian's description names no licence. The interface can start before the server. [Design](../superpowers/specs/2026-12-28-f4-api-contract-design.md) |
| 8 | 2026-12-28 | F4 | Bodies are read and written as `storage` only. Other formats, and parameters of the public reference that we don't support, get 400. | Ignoring them would lose text or return the wrong pages without a word. |
| 9 | 2026-12-28 | F4 | An outdated version number gets 409. Something that a person can see but not do gets 403, and what they can't see 404. | The reference doesn't say. Programs can tell a conflict from a mistake, and nobody learns that a hidden page exists. |
| 10 | 2026-12-28 | F4 | Errors under `/wiki` look like our own. `parentId` is null at the top of a space. Lists of values can be separated by commas or repeated. | The reference doesn't say. |
| 11 | 2026-12-28 | F4 | Lists of our own have at most 100 items, those of Confluence's API 250. | The UI guidelines ask for the first, programs for the second. |
| 12 | 2026-12-28 | P1 | New space keys have letters and digits only. Imported ones can have other characters. Capitals don't tell two keys apart. | The public documentation says the first and opens keys in either case. Personal spaces have usernames as keys. [Design](../superpowers/specs/2026-12-28-p1-spaces-design.md) |
| 13 | 2026-12-28 | P1 | A request for a private space, or with a field we don't know, gets 400. | Leaving it out could show a space to people who shouldn't see it. |
| 14 | 2026-12-28 | P1 | `users-bulk` leaves out ids that nobody has, and shows other people's email addresses only to administrators. | The reference doesn't say the first. Addresses are personal. |
| 15 | 2026-12-28 | P2 | Pages are ordered by a number with wide gaps. | A move writes one row. [Design](../superpowers/specs/2026-12-28-p2-pages-tree-design.md) |
| 16 | 2026-12-28 | P2 | Titles are unique among the current pages of a space, and capitals count. | Links in storage format name a page by space and title. An import must not fail on two titles that differ in capitals. |
| 17 | 2026-12-28 | P2 | Children of a deleted page move up. A home page can't be deleted. | The public documentation says the first. Every space needs somewhere for new pages to go. |
| 18 | 2026-12-28 | P2 | Renaming makes a new version. | The reference doesn't say. The history then shows who renamed it. |
| 19 | 2026-12-28 | P2 | A list of pages with their text can have fewer pages than `limit`. | Up to 250 long pages wouldn't fit in memory. Programs follow `next` anyway. |
| 20 | 2026-12-28 | P3 | Drafts don't expire. | They are someone's work, and there is at most one for each person and page. They go when they are published or thrown away, or when the page is deleted for good. |
| 21 | 2026-12-28 | P3 | The history loads 25 versions at a time without their text. | The text of a version loads when it is chosen, so a large page's history opens as fast as a small one's. |
| 22 | 2026-12-28 | P3 | Restoring makes a new version. If another page has the old title now, the page keeps its title. | Nothing is lost, and restoring always works. |
| 23 | 2026-12-28 | E1 | The editor is a copy of Gidora's, not a shared package. | They keep different things. [Design](../superpowers/specs/2026-12-28-e1-editor-design.md) |
| 24 | 2026-12-28 | E1 | Publishing over someone else's version is possible after seeing what they changed. | Their version stays in the history, so nothing is lost, and nobody is stuck. |
| 25 | 2026-12-29 | I1 | Reading an export keeps its structure in memory and its texts in a temporary file. One value may have at most 100 MB. | A large export needs little memory and no database. [Design](../superpowers/specs/2026-12-29-i1-read-export-design.md) |
| 26 | 2026-12-29 | I1 | Drafts, pages in the trash and other spaces than the exported one are left out. The report counts them. | Nobody expects them after a move, and what is missing can be seen before. |
| 27 | 2026-12-29 | A1 | Everyone needs an account to read. Reading without one isn't in 0.1.0. | It would touch every operation, and showing too much is the worse mistake. |
| 28 | 2026-12-29 | A1 | Rights only add up, and owners and administrators always have all of them. | One can see why someone has a right, and nobody can lock a space for good. [Design](../superpowers/specs/2026-12-29-a1-space-permissions-design.md) |
| 29 | 2026-12-29 | A1 | A new space is open to everyone who is signed in. A box makes it private. | A wiki is for sharing, and it was so before. |
| 30 | 2026-12-29 | A2 | Hiding a page hides everything below it, whatever is set there. | Nobody has to wonder about a visible page below a hidden one. [Design](../superpowers/specs/2026-12-29-a2-page-restrictions-design.md) |
| 31 | 2026-12-29 | A2 | A hidden page with pages below it can't be deleted. | They would move up and open. |
| 32 | 2026-12-29 | A2 | The owner of a page and whoever administers the space see it despite a restriction. | Otherwise a page could be lost for everyone when people leave. |
| 33 | 2026-12-29 | I2 | An import brings the whole history, unless `-versions` limits it. | What isn't brought is lost once Confluence is gone. [Design](../superpowers/specs/2026-12-29-i2-import-pages-design.md) |
| 34 | 2026-12-29 | I2 | Imported spaces are private, and restricted pages closed, until someone opens them. | Permissions aren't imported yet, and a mistake here would show secrets. |
| 35 | 2026-12-29 | I2 | A space is imported whole or not at all, and only once. | Running again after a failure makes no duplicates. |
| 36 | 2026-12-29 | I4 | Imported people have no access until an administrator matches them with accounts. | An email address in a file isn't proof. [Design](../superpowers/specs/2026-12-29-i4-import-people-permissions-design.md) |
| 37 | 2026-12-29 | I4 | An imported group is the group with the same name here, or a new, empty one. | The export doesn't say who was in it. The report names both kinds. This replaces 34 for spaces. |
| 38 | 2026-12-29 | I4 | Someone who left stays as a name that can't sign in. | Their pages keep their author. |
| 39 | 2026-12-29 | P4 | A file belongs to a page, not to a space. | The API has `pageId`, and the text names files of its page. So the page's rights and restrictions are also its files'. [Design](../superpowers/specs/2026-12-29-p4-files-design.md) |
| 40 | 2026-12-29 | P4 | Whoever can edit a page can add, replace and trash its files. Deleting for good is like for pages. | Files are part of the page, and the trash keeps them. |
| 41 | 2026-12-29 | P4 | In the list of files, the same name is a new version. In the editor, it gets a number. | Someone who adds a picture to the text doesn't want to change another one. |
| 42 | 2026-12-29 | P4 | Files have up to 100 MiB unless the server says otherwise. | Slides and videos are larger than Gidora's 25 MiB. |
| 43 | 2026-12-29 | E4 | When the text of a comment is deleted, the comment stays in the list with the text it was about. Restoring a version that has the text brings the mark back. | Nobody loses a discussion because of an edit. The API has the status `dangling` for it. [Design](../superpowers/specs/2026-12-29-e4-comments-design.md) |
| 44 | 2026-12-29 | E4 | A comment on a text is a mark in the page's document, and adding one makes no new version. | The storage format has an element for it, and a mark moves with its text. A comment is no change of the page. |
| 45 | 2026-12-29 | E4 | Whoever may comment in the space and sees the page can comment, reply and resolve, also if only others can edit the page. | The right to comment is one of its own, and a restriction for editing is about the text. |
| 46 | 2026-12-29 | E4 | Only the author changes a comment. The author can delete it while it has no replies, and the page's owner and the space's administrators always can. | Nobody's reply disappears because someone else deletes their own comment. |
| 47 | 2026-12-29 | I3 | A file that is missing or damaged in the export is left out and named in the report. The import goes on. | One bad file should not keep a whole space from moving. [Design](../superpowers/specs/2026-12-29-i3-import-files-comments-design.md) |
| 48 | 2026-12-29 | S1 | The server splits text into words itself and keeps them in PostgreSQL. Accents and case don't count, and a word is also found by its beginning. There are no word stems. | PostgreSQL knows few languages, and a wiki can have several. The same rules hold for all of them. [Design](../superpowers/specs/2026-12-29-s1-search-design.md) |
| 49 | 2026-12-29 | S1 | In languages without spaces, each two neighbouring characters are a word. | Any part of a text is found, without a dictionary for each language. |
| 50 | 2026-12-29 | S1 | A match in a page's title counts most, then one in a file's name, then one in the text. | Who types a title wants that page. |
| 51 | 2026-12-29 | E2 | Tables are edited with `prosemirror-tables` (MIT). | It is by the authors of the editor we use, and merged cells are hard to get right. It adds no other package. [Design](../superpowers/specs/2026-12-29-e2-tables-design.md) |
| 52 | 2026-12-29 | E2 | Column widths are whole pixels in a `colgroup`. What a page has there stays as written until a width or the number of columns changes. | That is where HTML has them, and editing one word shouldn't change the rest of a page. |
| 53 | 2026-12-29 | E2 | In a table, Tab goes to the next cell. After the last one it leaves the editor. | It is what people expect in a table, and nobody using a keyboard gets stuck. |
| 54 | 2026-12-29 | E3 | Panels, expandable sections, statuses, the table of contents and child pages are the macros of the same name. Columns are a layout. | Imported pages show them at once, and there is nothing to convert. [Design](../superpowers/specs/2026-12-29-e3-page-blocks-design.md) |
| 55 | 2026-12-29 | E3 | A panel says what kind it is in words, unless it has a title. Its colours are ours. | Nobody has to tell colours apart, and they can be read on light and dark. |
| 56 | 2026-12-29 | E3 | Headings have addresses made from their text, with `h-` before it. | They stay the same when headings around them change, and can't clash with other names on the page. |
| 57 | 2026-12-29 | E5 | A link to a page that someone can't see looks like one to a page that doesn't exist, with the text as it was written. | Anything else would tell them that the page is there, or its new title. [Design](../superpowers/specs/2026-12-29-e5-links-mentions-design.md) |
| 58 | 2026-12-29 | E5 | Links are stored by space and title. A table remembers which page they led to, and the title is brought up to date whenever a text is sent, also in storage format. | Links survive renames without changing the pages that have them. |
| 59 | 2026-12-29 | E5 | If a page gets a title that another one had, published links stay with the page that they led to. | Whoever wrote them meant that page. |
| 60 | 2026-12-29 | N1 | People watch pages that they create, edit or comment on. Once they stop, writing on the page doesn't start it again. Nobody watches a space by default. | Whoever worked on a page wants to know what happens to it, and "stop" has to hold. [Design](../superpowers/specs/2026-12-29-n1-watching-design.md) |
| 61 | 2026-12-29 | N1 | Whether someone may see a page is checked when a notification is made, listed, counted and sent by email. | Access can change in between. |
| 62 | 2026-12-29 | N1 | Emails have the page's title and who did what, but nothing of what was written. | Emails are kept and forwarded where our access rules don't reach. |
| 63 | 2026-12-29 | N1 | Importing tells nobody. | It would be thousands of old changes at once. |
| 64 | 2026-12-29 | I6 | An uploaded export can have up to 2 GiB. Whoever runs the server can change that, turn uploads off, or put larger files into a folder. | Exports with files are large, and a browser starts again from the beginning when an upload breaks off. [Design](../superpowers/specs/2026-12-29-i6-import-page-design.md) |
| 65 | 2026-12-29 | I6 | Only administrators see exports, and importing on the site is off until the server has a folder for them. | An export holds pages that only some people may see. |
| 66 | 2026-12-29 | I6 | One check or import runs at a time, on the server. | Imports wait for each other anyway, and closing the browser must not end one. |
| 67 | 2026-12-29 | I5 | An import converts no macros. The page shows the common ones as what they stand for, and names the rest. | It keeps decision 5, and what we can't show yet can be shown later without importing again. [Design](../superpowers/specs/2026-12-29-i5-import-macros-design.md) |
| 68 | 2026-12-29 | I5 | The page that a macro includes counts as a link to it. Pages that an included page includes are only named. | It follows a new title, and no page can include itself forever. |
| 69 | 2026-12-29 | I5 | What a macro would load from another site is a link. | Readers would be known to that site, and its code would run in the page. |
| 70 | 2026-12-29 | P5 | A page that comes back goes below the nearest page above it that is still there, or to the top of the space. If only some people may see one that is skipped, it is refused. | It is where people look for it, and coming back never opens a page to others. [Design](../superpowers/specs/2026-12-29-p5-trash-archive-design.md) |
| 71 | 2026-12-29 | P5 | Pages can take those below them along. What went together comes back together. | A whole part of a wiki can go and return. The compatible API still moves only the one page, as its documentation says. |
| 72 | 2026-12-29 | P5 | If another page has the title by then, the one that comes back gets a number in its title. | Refusing would ask someone to rename a page that they may not change. |
| 73 | 2026-12-29 | P5 | Whoever may delete pages may archive them and bring them back. | All three decide which pages are in the tree. |
| 74 | 2026-12-29 | E7 | A label can have any characters but spaces, control characters, commas and colons, in small letters. An import puts a hyphen in their place. | Every imported label fits, and languages other than English work. [Design](../superpowers/specs/2026-12-29-e7-labels-design.md) |
| 75 | 2026-12-29 | E7 | Changing labels needs the right to edit the page, but makes no version and tells nobody. | They sort pages. They aren't part of the text. |
| 76 | 2026-12-29 | R1 | Previews are numbered `0.1.0-rc.1` and so on, and there is no image `latest`. | It is the same as in Gidora, and nobody gets a new version without choosing it. [Design](../superpowers/specs/2026-12-29-r1-releases-design.md) |
| 77 | 2026-12-29 | R1 | A release stops at the start unless someone has to approve it. | GitHub makes a missing environment without reviewers, and a tag alone would publish. |
