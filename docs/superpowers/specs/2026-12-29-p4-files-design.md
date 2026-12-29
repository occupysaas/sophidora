# P4: Files and pictures on pages

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

People put files on a page and pictures in its text, and nothing gets lost when one is replaced.

## Approaches

| | For | Against |
|---|---|---|
| **Pieces in the database, moved to a bucket if there is one** (chosen) | One backup, no second service. Gidora does it | A large database without a bucket |
| Only a bucket | Small database | Everyone needs a second service |
| A folder on the server | Simple | A second backup, and only one server |

## Storage

- `stored_files` has the contents, in pieces of 512 KiB, so that parts of a file can be read.
- `attachments` are the files on a page, and `attachment_versions` say which contents each version has.
- A copied page has the files of the first page as new files with one version. They share the contents.
- An hourly job deletes contents that no version has had for 7 days. That includes uploads that stopped.
- With a bucket, each file moves there after it has arrived. The name in the bucket is stored first, so nothing there is unknown.
- If files are in a bucket and none is set up, the server doesn't start.

## Who may do what

Whoever can see a page can see its files. Whoever can edit it can add, replace and trash them. Every request checks this, also for a picture in the text.
Files of a page in the trash can't be changed.

## What browsers get

- Only PNG, JPEG, GIF and WebP are shown in the browser, and only if the content is one of them. Everything else is downloaded, with headers that keep it from running.
- Pictures in the text are sent with up to 1024 pixels a side, and in the list with up to 256. The server makes these copies when they are first asked for, two at a time, and turns photos upright. What can't be read is sent as it is.
- A link on the picture opens the whole one.
- After a change, pictures get a new address (`fresh`). Otherwise the browser would go on showing the old one.

## In the interface

- "Files" in the menu of a page opens a large dialog: a list with 50 files a page, a button to add some, and dropping them. Each file has a menu with its versions, replacing and deleting.
- In the editor, a button, dropping and pasting add files at that place. Pictures are shown, and others become a link. The place moves along with what is typed meanwhile.
- A selected picture has a field for its description.
- The session says how large files can be, so that the web app refuses a larger one before sending it.

## Checked

- Rights and restrictions of every operation, also by the number of a file.
- Reading at every border of a piece, from the database, from the bucket, and while the file moves.
- Errors of the bucket, uploads that stop, and eight uploads with one name at once.
- Names that try to leave the folder or to look like another type.
- In a browser: adding, replacing, deleting, pasting and publishing, on a desktop and a phone.

Not checked: a real bucket. The tests use a made-up one that checks signatures.
