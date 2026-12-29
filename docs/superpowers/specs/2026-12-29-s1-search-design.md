# S1: Text search

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

Someone finds pages by their title and text, and files by their name, among those they may see. They can narrow it
down by space, by who changed it last and by date, and see the matching words.

## Approaches

| Way | For | Against |
|---|---|---|
| PostgreSQL's own text search settings | Nothing to write | One language per text, and no words at all in Japanese, Chinese or Thai |
| Trigrams (`pg_trgm`) | Finds any part of a word | Nothing under three characters, a large index, weak ranking |
| **Our own words in PostgreSQL's index** | The same rules for all languages, with ranking | Some code to split words, no word stems |
| A separate search server | The best ranking | One more thing to run and to keep up to date |

## Words

- A run of letters and digits, in lower case and without accents. The first 100 bytes count.
- Chinese, Japanese, Thai, Lao, Khmer and Burmese: each two neighbours, and the last character by itself.
- All words must be there. Each also matches longer words that begin with it, but the whole word counts more.

## Ranking

A page's title, then a file's name, then the text. Longer texts count a little less. Among equals, the newer entry is first.

## Up to date

Triggers note each new page, version, title and file in `search_waiting`, in the same transaction. So the import and
everything that comes later is covered without knowing about search. The server reads the notes every second and writes
`search_entries`. With several servers, one at a time does it.

- A page or file that is locked is left for the next time. Otherwise deleting it could block both.
- One that can't be read is logged and left out, and the others go on.
- After the update to this version, all pages are read once, the newest first.
- The first megabyte of a page's text can be found.

## Access

The query uses the same rule as every other list of pages (`access.VisiblePage`), at the time of the search. So a new
restriction counts at once. Files follow their page. The trash isn't searched.

The filter for spaces needs a list to choose from: `GET /api/sophidora/1/spaces` has only the spaces that someone sees.

## Page

`/search`, in the navigation and as an icon at the top. What is looked for is in the address, so going back
shows the results again and a search can be sent to someone.

## Tests

Words and excerpts in several scripts, with a fuzz test. On the server: ranking, filters, parts, changes, the trash,
hidden spaces, restricted pages above others, a page that can't be read and one that is locked. In the browser: three
languages, light and dark, desktop and phone.
