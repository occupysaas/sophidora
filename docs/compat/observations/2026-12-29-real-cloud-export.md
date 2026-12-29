# A real XML export of Confluence Cloud

Observed on 2026-12-29 on the maintainer's own site, with made-up data, written through the documented REST API and
exported on the page for exporting a space. One space: 8 pages, a blog post, 5 comments, 2 files, one person.

## Observed

| What | How it looks |
|---|---|
| Choices | Everything, "with attachments", leaves out comments. Comments only come with "Select what to export" and "Include comments". |
| Comments | Class `Comment`, with `containerContent` for the page and `parent` for a reply. |
| Comments on a text | A collection `contentProperties` on the comment. Each `ContentProperty` has a `name` and a `stringValue`: `inline-comment` (`true`), `inline-marker-ref` and `inline-original-selection`. The marker is in the text of the page. A reply only has `inline-comment`. |
| A resolved comment | The property `status` with the value `resolved`. `status-lastmodifier` has the key of a person. |
| Mentions | `ri:user` with `ri:userkey`, which is the key of a `ConfluenceUserImpl`, although they were written with `ri:account-id`. |
| People | `ConfluenceUserImpl` with a key and a `name`, which is the email address. There is no `InternalUser`, and no full name. |
| Apps | Also `ConfluenceUserImpl`. Their name ends in `@connect.atlassian.com`. |
| Times | In UTC, although `timezoneId` in the descriptor was America/New_York. `status-lastmoddate` has the same moment in milliseconds. |
| Labels | `Label` with `name` and `namespace` (`global`), `Labelling` with `label` and `content`. |
| Permissions of the space | 126 `SpacePermission`. They name the space in `spaceId`, a plain value, and not in `space`. `allUsersSubject` can be `all-licensed-users` or `all-product-admins`. All had `active` `true`. |
| Restrictions | `ContentPermissionSet` with `owningContent`, `ContentPermission` with `userSubject` and `owningSet`, as in XWiki's guide. |
| Files | At `attachments/<page>/<file>/<version>`. Size and type are in the properties `FILESIZE` and `MEDIA_TYPE`. |
| Links to pages | Have `ri:version-at-save`, too. |
| Drafts | A page can have a draft with the same title, although nobody edited it in the editor. |

## Assumed

- `active` `false` means that a permission doesn't count. We leave such permissions out.

## Not tried

An export of self-hosted Confluence, groups, more than one person, a large space, and pages written in the editor.
