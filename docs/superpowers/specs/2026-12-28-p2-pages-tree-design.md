# P2: Pages and the page tree

Status: built (2026-12-28). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

People and programs can create, read, change, move, copy and delete pages, and find their way with a tree in the sidebar.

## Order

**Each page has a `place` among the pages with the same parent, a number with wide gaps.** A move writes one row: the middle of the gap.
After about twenty moves to the same spot the gap is used up, and only the pages with that parent get new numbers.

| Other approach | Why not |
|---|---|
| 1, 2, 3, … | A move to the start writes every sibling. |
| Each page names the one before it | Reading a list in order, or a part of it, is slow. |
| Text that sorts, such as `a0V` | Never needs new numbers, but the API has to answer with a number. |

**One change to a space's tree at a time.** Each locks the space first. Otherwise two moves at once could put two pages below each other.
Reading isn't held up.

## Rules

- **Every space has a home page.** A new page goes below it unless the request says otherwise. It can be replaced but not deleted. Spaces from before get one.
- **A title is there once in a space,** except in the trash. Capitals count.
- **A parent is a current page of the same space,** and never the page itself or one below it. The database refuses a parent in another space.
- **Deleting** moves a page to the trash. Its children move up to where it was, as the
  [public documentation](https://confluence.atlassian.com/doc/delete-or-restore-a-page-139429.html) says.
- **Deleting for good** needs the owner of the page or space, or an administrator. Everything else is open to everyone who is signed in until A1.
- **Copying** takes the newest version. Pages below it are called "new title: their title", with a number if that is taken. At most 999 of them.

## Text

- **`internal/storageformat` is the converter from the [study](2026-12-28-f3-page-format-study-design.md).** I2 uses it too. Anyone can send it a page, so it was changed where
  a small page could take minutes or gigabytes. `TestHardPages` has the pages that did.
- **A page has at most 5 MB** in storage format. A list with bodies ends early at 20 MB, with a link to the rest.
- **A document from an editor is checked:** known types and formatting only, and what we write from it can be read again.
- **Every version is stored from the start,** with author, time and note. P3 shows them. `version` already reads one.

## In the app

- **The sidebar** loads the children of a page when it is opened, 100 at a time.
- **A page has an address of its own,** so it isn't a dialog. Creating, renaming, copying, moving and deleting are small dialogs.
- **The text** is shown without ever using it as HTML. What we can't show yet is there with its name, and its source as text.
- **Moving** is done in a dialog, which works with a keyboard and on a phone. Dragging in the tree can come later.

## Left to others

- Writing text in the app: E1. Until then programs do it.
- Drafts, comparing and restoring: P3. Restrictions: A2. The trash: P5. Pictures and files: P4. Panels: E3. Links between pages that lead somewhere: E5.
