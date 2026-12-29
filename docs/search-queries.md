# The search query language

Programs, and people who like to type, can search with a query instead of fields. The language is
the part of Confluence's CQL that we know so far. Use it on the search page under "Query", or with
`GET /api/sophidora/1/search?cql=…`, and programs for Confluence with `GET /wiki/rest/api/search?cql=…`.

```
type = page and label = "how-to" and lastmodified > now("-4w") order by title
```

A search finds only what whoever asks may see. Archived pages count only if asked for.

## Fields

| Field | Compared with | Operators |
|---|---|---|
| `type` | `page` or `attachment`. Confluence's other types are accepted and find nothing, except `comment`, which is refused. | `=` `!=` `in` `not in` |
| `space` | The key of a space | the same |
| `id` or `content`, `parent`, `ancestor` | The number of a page. `id` also takes that of a file. | the same |
| `label` | A label of a page | the same |
| `creator`, `contributor`, `owner` | The id of an account, or `currentUser()`. A contributor made any version. | the same |
| `watcher` | Only `currentUser()`: the pages that you watch yourself, not those of a watched space | the same |
| `title` | The whole title, or words with `~` | the same, `~` `!~` |
| `text` | Words in the title and text of a page, or the name of a file | `~` `!~` |
| `created`, `lastmodified` | A time | `=` `!=` `<` `<=` `>` `>=` |

Files have no labels, parents, owners or watchers, so `label != old` finds them all.

## Words

- `text ~ "brake pads"` finds both words in any order. `text ~ "\"brake pads\""` finds them next to
  each other.
- `~` finds whole words, and `"brak*"` those that begin like this. Capitals and accents don't matter.

## Times

- `2026-12-31`, `"2026/12/31"` or `"2026-12-31 09:00"`, in UTC. A day is all of it: `<= 2026-12-31`
  includes that day, and `>` starts after it.
- `now()`, and `startOfDay()`, `endOfDay()` and the same for `Week` (from Monday), `Month` and
  `Year`. All take a step, such as `"-4w"`, with the units `y`, `M`, `w`, `d`, `h` and `m`.

## Together

- `and`, `or`, `not` and parentheses. **Without parentheses it goes from left to right**: `and` doesn't
  come before `or`.
- `order by` takes `created`, `id`, `lastmodified`, `space`, `title` and `type`, each with `asc` or
  `desc`. Without it the best matches come first, or the newest if there are no words to look for.
- Put quotes around a value with spaces or special characters.
- A query can have up to 10,000 characters, 100 comparisons and 1,000 values.

If something is wrong, the answer has status 400 and says in which line and column.
