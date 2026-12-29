# I6: Page to run an import

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

An administrator uploads an export or chooses one on the server, checks it, imports it, watches the progress and reads
the report, without a command line.

## The folder

`SOPHIDORA_IMPORT_DIR` names a folder. Without it, the page says that importing is turned off. Compose has a volume for
it.

- The page lists the zip files right in the folder. Links and names that lead elsewhere are refused.
- An upload is written to the folder as it arrives and gets its name once it is complete. If the name is taken, it gets
  a number. What an ended server left is removed after a day.
- `SOPHIDORA_IMPORT_MB` limits uploads: 2048 by default, 0 turns them off.
- Files stay until an administrator deletes them.

The importer also needs a place for a temporary file. The container is read-only, so with Docker the commands
`check-export` and `import` couldn't make one. Compose now sets `TMPDIR` to the volume.

## Running

`import_runs` has a row for each check or import. A unique index allows one that waits or runs. A server that has the
file takes it, so several servers can share a database.

- Every two seconds the server writes down the report so far, the number of pages, and that it is alive. The page asks
  as often while something runs.
- "Stop" ends it before the next page. A space arrives whole or not at all, as before.
- If the server says nothing for a minute, the run counts as stopped.
- A file that makes the importer fail ends the run, not the server.

A check writes the report of `sophidora check-export`. An import writes it too, and then what was imported.

## Access

Every operation is only for administrators. The import asks who gets the spaces, with the administrator as the
suggestion.

## Tests

On the server: who may, names that lead out of the folder, size limits, one at a time, a check that changes nothing, an
import for someone else, and runs that fail, are stopped or lose their server. In the browser: uploading, checking,
importing and deleting, in three languages, light and dark, on desktop and phone.
