# S2: Search query language

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

Programs written for Confluence search with CQL. They, and people, can ask the same here.
[The search query language](../../search-queries.md) says what it knows.

## Which fields

Those that we have data for, and that C1's search will be asked for: type, space, id, parent, ancestor,
label, creator, contributor, owner, watcher, title, text, created and lastmodified. The others give an
error that names them, so that no program takes a wrong answer for a right one.

## How it works

1. `internal/query` reads the text. The way it takes words apart and says where an error is comes from
   Gidora's JQL. Fields, functions, times and the order of AND and OR are CQL's.
2. `internal/search/query.go` makes conditions of PostgreSQL from it. What people write only goes in as arguments, or
   as words that have nothing but letters and digits left.
3. The rule for who may see a page is outside of the query, so no NOT or OR can get around it.

It is the same operation as the search with fields, `GET /api/sophidora/1/search`, with `cql`.

## Limits

- Lists can have any order, so the next part is found by counting. If something changes in between, a
  result can be skipped or come twice.
- 10,000 characters, 100 comparisons, 1,000 values, and 50 levels of parentheses.
- Suggestions while typing and saved searches are out of scope.

## Tests

The parser: what it reads, what it refuses and where, and random input. The server: each field and
operator, text next to each other, order, parts, archived pages, and pages that someone can't see. In
the browser: a wrong and a right query, in three languages, light and dark, on desktop and phone. With
20,000 pages each field took at most about 0.2 seconds, tried once by hand. 99 text comparisons took 3.
