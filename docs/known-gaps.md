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
| F4 | Programs can only read and write pages in storage format, not in Atlassian's document format (`atlas_doc_format`). Its reference isn't a permitted source yet. | They ask for `storage`. Anything else gets 400. |
| P1 | Spaces have no home page: `homepageId` is null and can't be set. | P2 adds it with the first pages. |
| P1 | Everyone who is signed in sees every space. | A1 adds permissions. Don't put anything confidential in a space before that. |
