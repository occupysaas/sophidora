# XML export, from XWiki's guide

Read on 2026-12-29 in a browser, in our own words:
[Confluence XML format](https://www.xwiki.org/xwiki/bin/view/documentation/extensions/admin/confluence/xml-format/) by the XWiki project, Creative Commons Attribution.
XWiki's code was not read. Nothing here was observed in a real export.

## The zip file

- `entities.xml` has the content, `exportDescriptor.properties` says what was exported, `attachments/` has the files.
  In some exports the names start with a space.
- The descriptor has `source` (`cloud`, or `server` if absent), `exportType` (`space`, or `all` for a backup of the site), `spaceKey` and `timezoneId`.
- A file is at `attachments/<id of the page>/<id of the file>/<version>`, with the ids of their newest versions.

## entities.xml

- The root is `hibernate-generic`. In it are `object` elements with a `class`, an `id`, `property` elements and `collection` elements.
- A property has a value, or the `id` of another object. Text is in CDATA. Dates look like `2026-01-02 03:04:05.678`.
- Objects, collections and ids have no reliable order. A relation can be there on one side only.
- **Page:** `title`, `space`, `parent`, `position`, `version`, `versionComment`, `contentStatus` (`current`, `draft`, `deleted`), `children` or `childrens`,
  `historicalVersions` on the newest version, `originalVersion` or `originalVersionId` on the old ones. The newest version keeps its id.
- **BodyContent:** `body`, `content` (whose it is) and `bodyType`: 0 is the old wiki markup, 1 plain, 2 the storage format. `]]>` in it is written `]] >`.
- **Attachment:** `title` or `fileName`, `containerContent` or `content`, `version` or `attachmentVersion`, `contentType`, `fileSize`.
- **Who and when:** `creator` and `lastModifier` have the key of a `ConfluenceUserImpl`. Older exports have names: `creatorName`, `lastModifierName`.
- **InternalUser** has the full name and email address. Only backups of a site have it.
- **SpacePermission:** `type`, and `group`, `userSubject` or `allUsersSubject`. **ContentPermissionSet** names its page, **ContentPermission** the set.

## Flaws to expect

Version numbers that are there twice, other spaces than the exported one, control characters, and characters that XML can't have.

## Not said there

- What a comment looks like. We expect the same properties as a page has, with `containerContent` and `parent`.
- Whether a newer `ContentPermission` has the key of a person instead of the name. We read both.

## Comments on a text, from Atlassian's Java API documentation

Read on 2026-12-29, in our own words, from the public documentation of self-hosted Confluence 6.6:
[Comment](https://docs.atlassian.com/atlassian-confluence/6.6.0/com/atlassian/confluence/pages/Comment.html),
[ContentProperty](https://docs.atlassian.com/atlassian-confluence/6.6.0/com/atlassian/confluence/content/ContentProperty.html) and
[the constants](https://docs.atlassian.com/atlassian-confluence/6.6.0/constant-values.html).

- A property of some content has a name, a text value and the content that it belongs to.
- A comment on a text has the properties `inline-comment`, `inline-marker-ref` and `inline-original-selection`. `status` says whether it is open or reopened, and `status-lastmodifier` who changed that.
- Not said there: how these look in `entities.xml`. We expect objects of the class `ContentProperty` with `name`, `stringValue`, and `contentEntity` or `content`,
  or a collection `contentProperties` on the comment. We also expect the value `resolved`, which the REST API has.

## Labels, from the public documentation of self-hosted Confluence

Read on 2026-12-29, in our own words:
[the class Label](https://docs.atlassian.com/atlassian-confluence/6.6.0/com/atlassian/confluence/labels/Label.html) and
[the help about labels](https://confluence.atlassian.com/doc/add-remove-and-search-for-labels-136419.html).

- A label has a name and a namespace. In `my:foo` the name is `foo`. There are also labels of teams.
- Labels are in lower case, have up to 255 characters, no spaces, and only `_` and `-` as special characters.
- Not said there: how these look in `entities.xml`. We expect objects of the class `Label` with `name` and `namespace`, and of the class
  `Labelling` with `label` and `content`, or a collection `labellings` on the page.
