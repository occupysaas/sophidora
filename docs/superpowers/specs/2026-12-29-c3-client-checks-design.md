# C3: Checks with unmodified programs

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

We know that real programs for Confluence work here, and hear of it when a change breaks one.

## Which programs

| | Licence | |
|---|---|---|
| md2conf 0.6.7 | MIT | Used. It publishes with version 2 of the API, and with version 1 where it must |
| mark 17.5.0 | Apache-2.0 | Used. It shows what programs miss that only know version 1 |
| atlassian-python-api 5.0.10 | Apache-2.0 | Not yet. It is a library, so we would test our own program |
| confluence.js 3.4.0 | MIT | Left out. Its checks of answers are derived from Confluence's API description, which names no licence and which we don't use |

The programs and what they need are only downloaded by the scripts. We distribute none of it. Three of
md2conf's packages are under the Mozilla Public License or the Python licence, which matters only for
what one distributes.

## How it works

`compat/clients` has a script for each program, in the way of Gidora's check with jira-cli. It downloads a
fixed version with its checksum, gives it an empty home directory, and looks at the result with requests
of its own. What can't work yet is checked too, with its message, so that the list in
[clients.md](../../compat/clients.md) stays true. The job `clients` runs both, and `gate` needs it.

We learned what the programs need from their documentation and their requests, through a small proxy that
wrote them down. We didn't read their code.

## What md2conf needed

| | |
|---|---|
| An address may end with `/` | A redirect would lose the body of the request |
| Creating or changing a page answers with its text | |
| `PUT /wiki/rest/api/content/{id}/child/attachment/{attachment}` | Changes the type and the comment of a file. A file keeps its name, and only its contents make it a picture |
| `mediaTypeDescription` and `fileId` of a file | |
| Properties of files | The same five operations as for pages, in the same table |
| `minorEdit` of a page's version | The people who watch the page aren't told. Whoever it newly mentions is |
| `createdAt` and `authorId` in a version, as `null` | Anything else is still refused, because the server sets them |
| `/spaces/DOCS/pages/4/Brakes`, also below `/wiki` | Leads to the page, because the program writes such links |

## Not done

Version 1 of `content` and `space`, which mark needs: decision 83 says why.
