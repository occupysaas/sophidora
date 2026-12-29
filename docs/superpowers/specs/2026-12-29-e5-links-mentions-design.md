# E5: Links between pages, and mentions

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

People link to a page by typing part of its title, and the link still works when that page is renamed or moved. They
see which pages link to one, and can mention someone.

## What is stored

A link stays what it is in storage format: the key of a space and a title (`ri:page`), and a mention is an account
(`ri:user`). Nothing is converted, and imported links work like new ones.

Titles change, so the table `page_links` remembers which page each link in the newest version of a page led to. It is
filled when a page is published. Imported pages and those from before this change go through the list that search
already works off.

A link leads to the first of these that is there and not in the trash:

1. The page that it led to when the page with the link was published. A rename fills this in first if it was open.
2. The page that has the title now.
3. The last page that had the title in an earlier version. Comments, drafts and old versions rely on this and the one
   above, as the table doesn't know them.

## Reading and writing

One function, `links.Fill`, goes over every document that is sent: pages, drafts, versions and comments, in our format
and in storage format. Links that lead somewhere get the title that the page has now. Our own format also says which
page or person it is, in `to` and `toName`. These two are taken out again when a document is saved.

## A page that someone can't see

A link to it looks just like one to a page that doesn't exist: the text as it was written, with a dotted line and the
hint "This page doesn't exist, or you can't see it." Neither the page's address nor its new title is sent. Saving the
text doesn't break the link for others. The list of pages that link here leaves out those that the reader can't see.

## Editor

- `[[` and part of a title lists pages, `@` and part of a name lists people. Escape closes only the list.
- The button for links searches pages as well as taking an address. With text selected, that text becomes the link.
- "Mention someone" is also in the menu "Add block", for those who don't know about `@`.
- An address of a page on this site is stored without the site's name.

## Not documented

The observations only name `ri:user`. The names of its attributes, `ri:account-id` and `ri:userkey`, are guesses. If one is
wrong, imported mentions show "Unknown person", and nothing is lost.

## Tests

On the server: renaming, copying, the trash, a title that another page takes over, a page that comes later, comments,
hidden pages on both ends, and what is stored. In the browser: choosing with keys and pointer, following links and the
list of pages that link here, in three languages, light and dark, on desktop and phone.
