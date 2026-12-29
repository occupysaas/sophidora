# N1: Watching, notifications and email

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

People hear about edits, comments and mentions, on the site and by email. Nobody hears about something that they can't
see.

## Who hears what

| What happens | Who hears of it |
|---|---|
| A page is edited, or gets a comment | Whoever watches the page or its space |
| A page is created or copied | Whoever watches the space |
| Someone is mentioned on a page or in a comment | They do, once. Editing the text later doesn't tell them again |

Nobody hears of what they did themselves. Someone who is mentioned in a comment on a page that they watch hears only of
the mention.

**By default** people watch the pages that they create, edit or comment on. Stopping holds, also for a page in a space
that they watch. Nobody watches a space until they choose to.

## Storage

- `page_watches` has a row for whoever watches a page or stopped. `space_watches` has only those who watch.
- `notifications` has a row for each person and event. It names the page, and never copies its title. Rows go after 90
  days.
- Several edits of a page by one person are one notification until it is read.

They are made in the transaction that saves the page or comment, so neither is there without the other.

## Access

It is checked when a notification is made, listed and counted, and again just before an email is sent. The first and
last ask about many people and one page. `hidden_pages` would look through all restricted pages for each of them, so
the function `sees_page` looks only at the pages above that one. A test compares both rules.

## Email

- It waits for one minute after a comment or mention, and ten after an edit. Everything that waits for a person goes
  into one email.
- It says who did what and on which page, but nothing of what they wrote.
- What was read on the site meanwhile isn't sent, and nothing after a day.
- What an email is about is taken from the list first and put back if the mail server fails. So several servers can run,
  and nothing is sent twice.
- It is in the language that the person last chose on the site.
- Each has a link that turns emails off, without signing in. Mail programs can use it as a button (RFC 8058). The page
  needs a click, because mail scanners open links.

## Site

- A bell with the number of unread ones is in the header. On phones it takes the place of search, which is in the menu.
- Opening a page marks what is about it as read.
- "Watch page" is in the page's menu, "Watch space" on the page of the space, and the setting for email on the account
  page.

## Tests

On the server: who hears what, stopping, mentions, hidden pages, both access rules, what emails say, when they wait, are
given up or tried again, and turning them off. In the browser: watching, the bell, the list and the setting, in three
languages, light and dark, on desktop and phone.
