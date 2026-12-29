# F3: Page format study

Status: done (2026-12-28). The maintainer asked for the work to go ahead without separate
approvals, so this page is spec, plan and result. The code is in [spikes/page-format](../../../spikes/page-format/README.md).

## Question

What do we store for a page, so that Gidora's editor can edit it, programs can read and write
Confluence's storage format, and nothing is ever dropped?

## Approaches

| | Editor | Storage format for programs and import | Risk |
|---|---|---|---|
| **A. Gidora's document (JSON), storage format made from it (chosen)** | Works today, tables included | Converted both ways, in one place on the server | A gap in the converter. Answered by checking each conversion |
| B. Storage format | A second editor model, different from Gidora's | Nothing to do | Every reader, such as search, links and mentions, has to parse XML |
| C. Both | As A | As B | Two truths, which differ after the first edit |

## Decision

Store Gidora's document. Its names are kept, and these are added:

- **`macro` and `inlineMacro` for every macro, known or not:** its name, its parameters, and its rich
  body as ordinary content. `code` is the exception: it becomes `codeBlock`, which the editor has.
- **`storage` and `inlineStorage`** for anything else we don't know, as it was written.
- **`paragraph` with `bare`** for text that had no `p` around it, as in most cells and list items.
- **`storage` in the attributes** of any node, for attributes that we don't use.

### A macro without an equivalent

It is stored like any other macro. Only how it is shown depends on its name:

- **With a rich body:** a frame with the macro's name around its content, which can be read, searched and edited.
- **Without one:** a placeholder with the macro's name, its parameters and its plain text.

So support for one more macro is only a new way to show it. Pages that already have it need no migration.

### Nothing is dropped

After reading a page, the converter writes it back and compares. A block that comes back different is
kept as it was written. A page that can't be read at all is kept whole. So a gap in the converter shows as a
placeholder, never as a loss.

"Same" ignores only how a page is written: the order of attributes, parameters and nested formats, entities, CDATA,
and spaces between blocks.

## Results

- Eight made-up pages come back the same: text, tables, layouts, macros, tasks, links and pictures, unknown content, and one with broken XML.
- They also survive Gidora's editor. In the five where it found a paragraph it knows, a sentence was typed, and nothing else changed.
- About two million random changes to them were kept as well. They must be valid UTF-8.
- A long page of 450 kB takes 912 kB as a document, twice as much, before PostgreSQL compresses it.
- Reading that page with the check took 0.26 seconds, and writing it 0.08 seconds, on a laptop.

## What later items have to do

- **F4:** read in a browser which bodies the v2 API accepts. If it offers Atlassian's document format too, macros need
  a second conversion there, and its reference isn't in [CLEAN_ROOM.md](../../../CLEAN_ROOM.md) yet: ask the maintainer.
- **E1:** Gidora's editor drops empty lines at the end when it saves. Pages must keep them. Give the editor `macro`, `layout`,
  `taskList`, `image` and `resourceLink`: until then it keeps them as unknown content that can't be edited.
- **I1:** repair invalid UTF-8 before reading a page.
- **I2:** write the converter for the product from this one, with its samples, fuzzing and a limit on size. Count each
  `storage` node and unknown macro in the import report.
- **All that show pages:** `storage` is someone else's markup. Show it as text, never as HTML.

## Not tried

- Real pages: I7.
- `thead` and `tfoot`, and `pre`, are kept as written. Whether that is good enough depends on how often I1 finds them.
