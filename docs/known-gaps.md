# Known gaps

What doesn't work yet and isn't an item on the [roadmap](paths/README.md) by itself.

| Since | Gap | Until then |
|---|---|---|
| F2 | People can't change or reset their own password. | Whoever runs the server uses `sophidora set-password`. |
| F2 | There are no pages for accounts or API tokens. | `sophidora add-user`, and the API for tokens. |
| F2 | One sign-in provider, without groups from it. Someone needs an account before their first single sign-on. | `sophidora add-user -no-password` |
| F2 | Nothing sends email yet except `sophidora test-email`. | |
| F2 | Pull requests aren't checked against GitHub's list of vulnerable packages. That needs a public repository. | `security.yml` checks each week and when packages change on `main`. |
| F2 | If a proxy isn't named in `SOPHIDORA_PROXIES`, or someone on your own private network pretends to be one, wrong passwords are only counted for each account, not for each network. Counting them for the proxy would lock everyone out at once. | Name your proxies. The log warns when one isn't named. |
| F2 | Files and S3 storage weren't copied. | P4 copies them from Gidora, when there are pages to put them on. |
| F2 | Five languages, of Gidora's 31. | Later items add more once the pages have settled. |
| F4 | Programs can only read and write pages in storage format, not in Atlassian's document format (`atlas_doc_format`). Its reference is a permitted source since 2026-12-28, but nobody has built it yet. | They ask for `storage`. Anything else gets 400. |
| P2 | Pages that were never published, private pages and Confluence's other values for `status` get 400. | A2 for private pages. Drafts of published pages have an operation of their own. |
| P2 | Nobody can bring a page back from the trash. | P5. It isn't lost: only its owner, the owner of the space and administrators can delete it for good. |
| P3 | Comparing shows words and says when only formatting changed, but not which formatting. | Later, if people miss it. The tab with the page shows how it looked. |
| E1 | Pictures are shown as a placeholder with their name, and can't be added. | P4. The editor keeps them. |
| E1 | Rows and columns of a table can't be added or removed. Only the text in the cells can be changed. | E2. Pasted tables arrive whole. |
| E1 | Nobody can choose the language of a code block, or change the settings of a macro. | E3. Both are kept. |
| I1 | Reading an export was only tested with made-up files, not with a real one. How comments look in it is a guess. | `sophidora check-export` changes nothing. Compare its numbers with your space. |
| I1 | Blog posts of an export are only counted. Pages in the old wiki markup become plain text. | The report names such pages. |
| A1 | Everyone who is signed in can find the names of all people and groups. | They are needed to choose from. Don't put a secret in the name of a group. |
| A2 | Whoever gives a page the title of a hidden page learns that the title is taken. | Don't put a secret in a title. |
| A2 | With thousands of separately restricted pages, every read gets slower: 0.3 s with 10,000. | One restriction on a page above them costs far less. |
| I2 | Importing was only tested with made-up exports. | Try it on a copy of your database first. |
| I2 | An imported space isn't updated from a newer export, and can't get another key if its own is taken. | Export when nobody writes in Confluence any more. |
| I4 | Matching someone with the wrong account can't be undone. | The dialog says so. Restore a backup. |
| I4 | The export doesn't say who is in a group. | Add people on the page "Groups". |
