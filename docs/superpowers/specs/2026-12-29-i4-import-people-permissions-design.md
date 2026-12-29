# I4: Match people, and import permissions

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

After an import, the same people can see and change the same pages as before.

## Sources

- The names of permissions, and what they allow: [Remote Confluence methods](https://developer.atlassian.com/server/confluence/remote-confluence-methods/).
- How restrictions work: [Page restrictions](https://confluence.atlassian.com/doc/page-restrictions-139414.html).

## Permissions of a space

| In the export | Here |
|---|---|
| VIEWSPACE | view |
| EDITSPACE | create, edit |
| REMOVEPAGE | delete |
| COMMENT | comment |
| SETSPACEPERMISSIONS | administer |
| Any other | Left out, and counted in the report |

- Whoever has permissions without VIEWSPACE gets none. They couldn't see the space there either.
- What was open without an account is open to everyone who is signed in ([decision 27](../../compat/decisions.md)).
- The account `-owner` stays the owner of the space.

## Groups

The export has their names, but not who is in them. A group with the same name here is used. Otherwise a new one is made, with nobody in it.
The report names both, because whoever is in a group that was here already gets access at once.

## Restricted pages

| In the export | Here |
|---|---|
| Only for editing | "edit", with the list |
| Only for viewing | "view", and all in the list can edit |
| Both | "view", and those in both lists can edit. Someone who is only in the list for editing is left out |
| Of a kind that we don't know | "view". Nobody is added |

The page stays restricted whoever is in the list. The owner of the page is `-owner`, not its author, because an owner always has access.

## Someone without an account

Each person of the export becomes someone who can't sign in ([I2](2026-12-29-i2-import-pages-design.md#people)). They hold the name, the pages and the places in lists.
This is also the placeholder for someone who left: they just stay.

| Way to match | |
|---|---|
| Ask before the import | It can't start until all is answered, which can be hundreds of people |
| At once, by email address | An address in a file would be enough to get access |
| **Later, on a page for administrators** | The import is done, and nobody has access until an administrator says so |

On "Imported people", an administrator chooses the account of one person, or matches all whose email address an account has.
The account then gets everything of theirs, also in later imports, and the placeholder is gone. If both are in a list, both count.
It can't be undone, because afterwards nobody knows which page came from whom. The dialog says so.

`TestMatchingKnowsEveryColumn` lists each column that names a person. It fails when one is added, so that matching isn't forgotten.
