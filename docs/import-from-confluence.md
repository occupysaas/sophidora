# Moving from Confluence

How to bring a space from Confluence to Sophidora. Tried with a small space of Confluence Cloud. **An import from self-hosted
Confluence has never been tried with a real export,** only with files made after its documentation. Check the report closely,
and look at some pages. If you have such an export, [you can help](https://github.com/occupysaas/sophidora/issues/89).

## 1. Export the space

In Confluence, open the settings of the space, then the page for exporting it, and choose XML.

**On Confluence Cloud, choose "Select what to export" and keep "Include comments" on.** The first choice, which exports
everything, leaves out comments.

The file has the texts, names and email addresses of a whole space. Keep it where only you can read it.

## 2. Check it

This reads the file and changes nothing:

```bash
sophidora check-export -file space.zip
```

It counts what is in the export and says what can't be brought. Compare the numbers with your space.

## 3. Import it

Make a [backup](../README.md#upgrade) first. Then use the page "Import from Confluence", or:

```bash
sophidora import -file space.zip -owner you@example.com
```

## 4. Say who is who

Nobody from the export can sign in by it. Add accounts for them, then open "Imported people". Sophidora suggests the account
with the same email address. What someone wrote and may do then belongs to that account. This can't be undone.

New groups are empty, because an export doesn't say who was in them. Fill them on the page "Groups".

## What to look at afterwards

- **Permissions.** What everyone with a Confluence licence could do, everyone who is signed in can do here.
- **Pages with macros** that the report lists as unknown. They are kept, and shown as placeholders.
- **What doesn't come along:** drafts, the trash, blog posts, templates, and permissions of apps. The rest is in
  [Known gaps](known-gaps.md).
