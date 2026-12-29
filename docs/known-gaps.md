# Known gaps

What doesn't work yet and isn't an item on the [roadmap](paths/README.md) by itself.

| Since | Gap | Until then |
|---|---|---|
| F2 | People can't change or reset their own password. | Whoever runs the server uses `sophidora set-password`. |
| F2 | There are no pages for accounts or API tokens. | `sophidora add-user`, and the API for tokens. |
| F2 | One sign-in provider, without groups from it. Someone needs an account before their first single sign-on. | `sophidora add-user -no-password` |
| F2 | Pull requests aren't checked against GitHub's list of vulnerable packages. That needs a public repository. | `security.yml` checks each week and when packages change on `main`. |
| F2 | If a proxy isn't named in `SOPHIDORA_PROXIES`, or someone on your own private network pretends to be one, wrong passwords are only counted for each account, not for each network. Counting them for the proxy would lock everyone out at once. | Name your proxies. The log warns when one isn't named. |
| F2 | Five languages, of Gidora's 31. | Later items add more once the pages have settled. |
| F4 | Programs can only read and write pages in storage format, not in Atlassian's document format (`atlas_doc_format`). Its reference is a permitted source since 2026-12-28, but nobody has built it yet. | They ask for `storage`. Anything else gets 400. |
| P2 | Pages that were never published, private pages and Confluence's other values for `status` get 400. | A2 for private pages. Drafts of published pages have an operation of their own. |
| P3 | Comparing shows words and says when only formatting changed, but not which formatting. | Later, if people miss it. The tab with the page shows how it looked. |
| I1 | Reading an export was tested with made-up files and [one small real export](compat/observations/2026-12-29-real-cloud-export.md) of Confluence Cloud, not with one of self-hosted Confluence. | `sophidora check-export` changes nothing. Compare its numbers with your space, and [tell us](https://github.com/occupysaas/sophidora/issues/89) how it went. |
| I1 | Blog posts of an export are only counted. Pages in the old wiki markup become plain text. | The report names such pages. |
| A1 | Everyone who is signed in can find the names of all people and groups. | They are needed to choose from. Don't put a secret in the name of a group. |
| A2 | Whoever gives a page the title of a hidden page learns that the title is taken. | Don't put a secret in a title. |
| A2 | With thousands of separately restricted pages, every read gets slower: 0.3 s with 10,000. | One restriction on a page above them costs far less. |
| I2 | Importing was tested with made-up exports and one small real one. | Try it on a copy of your database first. |
| I2 | An imported space isn't updated from a newer export, and can't get another key if its own is taken. | Export when nobody writes in Confluence any more. |
| I4 | Matching someone with the wrong account can't be undone. | The dialog says so. Restore a backup. |
| I4 | The export doesn't say who is in a group. | Add people on the page "Groups". |
| P4 | Pictures from other sites, and files on other pages, are shown as their name. | Add the picture to the page. The text keeps what it had. |
| P4 | Nobody can bring a file back from the trash. | It isn't lost: only the owner of the page, the owner of the space and administrators can delete it for good, through the API. |
| P4 | The editor can't choose a file that is on the page already, or change the size of a picture. | Add it again. A width from Confluence is kept. |
| P4 | Nothing limits what all files of a space use together, and files can't move from a bucket back to the database. | Watch the size of the database or the bucket. |
| P4 | WebP pictures have no smaller copies. | They are sent whole. |
| E4 | A comment can only be about text within one paragraph or heading, and not about code. | Select a part of it, or comment on the page. |
| E4 | Older texts of a comment aren't kept, and a deleted comment can't come back. | It says "edited". The dialog asks before deleting. |
| E4 | Selecting text to comment on needs a mouse, a touch screen or the browser's caret browsing. | Comment on the page. All comments on the text are also in the list under it. |
| E4 | A copied page keeps the marks of the comments in its text, but not the comments. | Nobody sees them. They only show in storage format. |
| I3 | Comments on a text were only checked with an export of Confluence Cloud. If self-hosted Confluence writes them in another way, they arrive as comments on the page. | Compare a page with such comments after the import. |
| S1 | Only the beginning of a word is found, not its middle, and not its other forms: "brake" finds "brakes", but "brakes" doesn't find "brake". | Search for the shorter word. |
| S1 | In languages without spaces, a longer text is found wherever all its pairs of characters are, also apart from each other. | The words that match are marked in the result. |
| S1 | The filters for dates count days in UTC. | Choose a day more. |
| S1 | Comments can't be searched. | They are on their page. |
| S2 | The query language has no `mention`, `macro`, `favourite`, `fileExtension`, `pageStatus` and `subtype`, no functions for recent or favourite things, and only `*` at the end of a word. | It says so. The rest is in [the search query language](search-queries.md). |
| S2 | `text` doesn't look in labels, and `watcher` only knows yourself. | Add `or label = …`. |
| C1 | The compatible API has no permitted operations, versions of comments, labels of spaces and files, and no properties of anything but pages and files. | It answers 404. |
| C1 | The compatible search can't `expand` the text of pages, takes no `cqlcontext`, and doesn't mark what was found in an excerpt. | It says so. Read the text with `/wiki/api/v2/pages?id=…&body-format=storage`. |
| C1 | A copied page has no properties, and an import doesn't bring any. | The program that wrote them can write them again. |
| C3 | md2conf stops at once if the server has a single space. | Add another space. |
| C3 | The compatible API can't give a file another name. | Add it with the new name. |
| E2 | Column widths in percent stay as they are, but adding, removing or resizing columns drops them. | Set widths in pixels. |
| E2 | A table whose heading is in a `thead` element, or with more than 200,000 cells, is shown but can't be edited. | Change it in storage format. |
| E2 | Only one row or column moves at a time. | Move them one after the other. |
| E2 | Dragging the edge of a column needs a mouse. | "Set column width" in the menu for columns. |
| E3 | Panels don't show colours and icons that a page sets for them, and a table of contents ignores all settings but its levels. | The settings are kept. |
| E3 | A list of child pages has one level. | The settings are kept. |
| E3 | The settings of other macros can't be changed in the editor. | Change them in storage format. |
| E3 | In the editor, the table of contents and the list of child pages only show their name. | Publish to see them. |
| E5 | How an export names people in mentions was only checked with one of Confluence Cloud. If another way is used, they show "Unknown person". | The text keeps what it had. |
| E5 | If another page takes over an earlier title, links with that title in comments, drafts and old versions lead to the new one. | Links in published pages stay right. |
| E5 | Links in comments don't count for "Pages that link here". | Search for the title. |
| N1 | Notifications about edits don't say what changed. | "History" on the page compares versions. |
| N1 | Nobody can turn off only some kinds of notifications. | Stop watching the page or space. Mentions always arrive. |
| N1 | The number on the bell is up to a minute old. | It is also looked up whenever another page opens. |
| N1 | Someone who watches a space hears of a page's edits by programs, too. | Several edits by one account are one notification until it is read. |
| I6 | The report of a check or import is in English. | The rest of the page is in every language. |
| I6 | An upload that breaks off starts again from the beginning. | Put large exports into the folder on the server. |
| I6 | "Stop" waits until the export has been read. | It then ends before the next page. |
| I6 | Uploading needs a folder with hard links, which some network drives and FAT don't have. | Put the file into the folder on the server. |
| I5 | Macros about labels, recent changes, blog posts, tasks and the page tree aren't shown, nor are files on other pages. Jira macros render live only when Gidora is configured. | The page names them with their settings. They are kept. |
| I5 | Which macros are common was chosen without a report from the export of a large site. | The report of a check lists macros that Sophidora doesn't know. |
| I5 | Lists of files and galleries ignore their filters, order and columns. | The settings are kept. |
| I5 | Search finds the text of an included page only on that page. | "Pages that link here" lists those that include it. |
| P5 | Nobody can change an archived page, comment on it or add files. | Bring it back first. |
| P5 | Nothing leaves the trash by itself. | Delete it for good on the page "Trash and archive" of the space. |
| P5 | A page that comes back goes to where it was, or to the end if that place is gone. The pages that moved up when it went stay where they are. | Move them. |
| R1 | Nothing checks that a restored database and a bucket have the same files. | Copy the database first and then the bucket. |
| R1 | The programs for macOS and Windows aren't signed, so these systems warn about them. | The release says how to check where a file is from. |
| E6 | Templates can't have files, and have no history. | Add files to the page. |
| E6 | An import doesn't bring the templates of a space. | Make them again from a page. |
| E7 | How an export has labels was only checked with one of Confluence Cloud. If it is different elsewhere, they are missing. | The report counts pages with labels. |
| E7 | Spaces and files have no labels, and nobody can rename a label everywhere at once. | Change it on each page. The search finds them. |
| E7 | The history doesn't say who changed labels. | It shows changes of the title and the text. |
| R2 | API tokens don't expire. | `sophidora set-password -revoke-tokens` ends all of an account. |
| R2 | Whoever adds a space learns whether a hidden one has its key. | Don't put a secret in a key. |
| R2 | Nobody but the author of most of the code has reviewed its security. | [The review](reviews/2026-12-29-security.md) says where to look first. |
| I7 | Times in an export of self-hosted Confluence are read in the time zone that it names. Confluence Cloud names one, too, but writes UTC. | Compare the time of a page after the import. |
| C2 | Version 1 of the API (`/wiki/rest/api`) handles pages, spaces, child pages, attachments, labels, history, versions, and reading restrictions, not blog posts, writing restrictions, or non-`storage` body formats. | Ask for `page` and `storage`, and change restrictions through Sophidora's own API. |
| G1 | Issues can't be created or edited from a Sophidora page, and showing Sophidora pages inside Gidora is a separate item (G2). | Open the issue link in Gidora to create or edit issues. |
