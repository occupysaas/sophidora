# E6: Page templates

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

A new page can start from a text that someone prepared.

## Whose templates

| | Who changes them | Where they can be used |
|---|---|---|
| Of a space | Whoever administers the space | In the space, by all who can create pages |
| Of the server | Server administrators | In every space |
| Ours: meeting, decision, instructions, project | Nobody | In every space |

Ours are part of the app, in the language of whoever uses one. They are short: a few headings with
room below them.

## In the app

- "Create page" asks for a template. Without one the page is empty, as before.
- The space's page leads to its templates. Those of the server are in the navigation of administrators.
- A template starts empty or with the text of a page, without the marks of its comments. It is
  changed in the same editor as a page.
- If two people change one at the same time, the second is told, and nothing is overwritten.

## Limits

- A space, and the server, can have up to 100 templates, with names of up to 200 characters that differ in more than
  capital letters.
- A template has no files, history or drafts. A page made from one doesn't know it, and stays as it
  is when the template changes.
- Forms with variables are out of scope, and an import doesn't bring templates.

## Operations

`/api/sophidora/1/templates` lists and creates, `/templates/{id}` reads, changes and deletes. `POST /pages` creates a page with a
document from the editor. A space that someone can't see has no templates for them, like one that
isn't there.

## Tests

On the server: rights, names, conflicts, the limit, links and hidden spaces. In the browser: from a page to a
template to a page, each of ours, and someone who can't change them, in three languages, light and
dark, on desktop and phone.
