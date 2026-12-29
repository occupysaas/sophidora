# After 0.1.0

What may come after the first release. [The roadmap](paths/README.md) has the items up to then.

**[Vote for what you need](https://github.com/occupysaas/sophidora/issues?q=is%3Aissue%20state%3Aopen%20label%3Aroadmap-vote%20sort%3Areactions-%2B1-desc)**: add a 👍 to its issue. Is it missing? Make a
[feature request](https://github.com/occupysaas/sophidora/issues/new?template=feature-request.yml).

## Items

The numbers are names, not an order.

| | Item | What it is | Vote |
|---|---|---|---|
| 1 | Live editing by several people at once | Today each person has a draft of their own, and publishing over someone else's change is a conflict to resolve. | [#69](https://github.com/occupysaas/sophidora/issues/69) |
| 2 | Import straight from Confluence Cloud | Today a space comes over as an XML export that someone makes and uploads. | [#70](https://github.com/occupysaas/sophidora/issues/70) |
| 3 | Update an imported space from a newer export | Today what is there already is left alone, so a team has to move in one step. | [#71](https://github.com/occupysaas/sophidora/issues/71) |
| 4 | Blog posts | Writing them in a space, and importing them. Today an import only counts them. | [#72](https://github.com/occupysaas/sophidora/issues/72) |
| 5 | Whiteboards | Boards for drawing and arranging notes together, in the page tree. | [#73](https://github.com/occupysaas/sophidora/issues/73) |
| 6 | Databases | Structured lists with fields and views, in the page tree. | [#74](https://github.com/occupysaas/sophidora/issues/74) |
| 7 | Slides | Showing a page as a presentation. | [#75](https://github.com/occupysaas/sophidora/issues/75) |
| 8 | Add-ons made for Confluence | Running them, or the most used of them, in Sophidora. Name the add-on in a comment if nobody has yet. | [#76](https://github.com/occupysaas/sophidora/issues/76) |
| 9 | More macros | Tasks, recent changes, pages by label, the page tree and Jira macros. Today such a macro is kept, and shown as its name and settings. Name the macro in a comment if nobody has yet. | [#77](https://github.com/occupysaas/sophidora/issues/77) |
| 10 | Pages for accounts, passwords and API tokens | Adding and deactivating people, changing or resetting one's own password, and tokens that expire. Today that takes commands and the API. | [#78](https://github.com/occupysaas/sophidora/issues/78) |
| 11 | Single sign-on: groups and new accounts | Groups from the provider, an account at the first sign-in, and more than one provider. | [#79](https://github.com/occupysaas/sophidora/issues/79) |
| 12 | Better search | Finding comments, and other forms of a word: "brakes" doesn't find "brake" today. | [#80](https://github.com/occupysaas/sophidora/issues/80) |
| 13 | Atlassian's document format in the API | Reading and writing pages as `atlas_doc_format`. Today programs have to use storage format. | [#81](https://github.com/occupysaas/sophidora/issues/81) |

Smaller things that don't work yet are in [Known gaps](known-gaps.md).

## How votes set the order

1. A 👍 on the issue is a vote. Other reactions and comments don't count.
2. The maintainer looks at the votes before scheduling each item after 0.1.0. More votes come first, unless an
   item needs another one before it or costs far more than the next. The issue then says why.
3. A scheduled item gets a brief in [docs/paths](paths/README.md) and an issue labelled `path`, which people can claim.
   Its vote issue links there and is closed.
4. A feature request that fits becomes an item here with the label `roadmap-vote`. Votes on the request stay with it.

Votes never hold up 0.1.0, security fixes or bugs.
