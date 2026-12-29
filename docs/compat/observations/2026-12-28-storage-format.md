# Storage format, from the public documentation

Read on 2026-12-28. In our own words. Nothing here was observed in a running Confluence.

## Pages

From [Confluence Storage Format](https://confluence.atlassian.com/doc/confluence-storage-format-790796544.html)
(Data Center 11.1).

- A page is XHTML without a root element. Elements of its own have the prefixes `ac:`, `ri:` and,
  in templates, `at:`.
- **Text:** `h1` to `h6`, `p`, `br`, `hr`, `blockquote`, `pre`, `ul`, `ol`, `strong`, `em`, `u`, `sub`, `sup`,
  `code`, `small`, `big`. Struck-out and coloured text is a `span` with a `style`, alignment a `style` on `p`.
- **Tables:** `table`, `tbody`, `tr`, `th`, `td`, with `rowspan` and `colspan`.
- **Layouts:** `ac:layout` has `ac:layout-section` with `ac:type`, which has `ac:layout-cell`. Types: `single`,
  `two_equal`, `two_left_sidebar`, `two_right_sidebar`, `three_equal`, `three_with_sidebars`.
- **Tasks:** `ac:task-list` has `ac:task`, which has `ac:task-status` and `ac:task-body`. Only the status
  `incomplete` is shown.
- **Links:** `ac:link` holds what it leads to and a text: `ac:plain-text-link-body` with CDATA, or
  `ac:link-body` with some formatting. Without a text, Confluence makes one. `ac:anchor` names a place on the page.
- **Pictures:** `ac:image` holds `ri:attachment` or `ri:url`. Among its attributes are `ac:alt`, `ac:width` and `ac:align`.
- **What links lead to:** `ri:page`, `ri:blog-post`, `ri:attachment` (which can hold its page), `ri:url`,
  `ri:shortcut`, `ri:user`, `ri:space`, `ri:content-entity`.
- **Emoticons:** `ac:emoticon` with `ac:name`.

## Macros

The current pages show no storage format for macros. The older ones for Confluence 5.7 and 5.9 do.

- `ac:structured-macro` with `ac:name`, then `ac:parameter` elements with `ac:name`, then at most one body.
- `ac:rich-text-body` holds ordinary content: [note](https://confluence.atlassian.com/spaces/CONF57/pages/701435036/Note+Macro),
  [panel](https://confluence.atlassian.com/conf59/panel-macro-792499179.html),
  [expand](https://confluence.atlassian.com/conf59/expand-macro-792499106.html),
  [section](https://confluence.atlassian.com/conf59/section-macro-792499196.html), which holds `column` macros.
- `ac:plain-text-body` holds CDATA: [code](https://confluence.atlassian.com/conf59/code-block-macro-792499083.html).
- No body: [status](https://confluence.atlassian.com/conf59/status-macro-792499207.html),
  [toc](https://confluence.atlassian.com/conf59/table-of-contents-macro-792499210.html),
  [children](https://confluence.atlassian.com/conf59/children-display-macro-792499081.html),
  [attachments](https://confluence.atlassian.com/conf59/attachments-macro-792499069.html).
- A parameter can hold an `ac:link` instead of text, as in children.
- A parameter without a name is written in two ways: `ac:parameter` with an empty `ac:name`
  ([include](https://confluence.atlassian.com/conf59/include-page-macro-792499125.html)), or `ac:default-parameter`
  inside the older `ac:macro` ([excerpt-include](https://confluence.atlassian.com/conf59/excerpt-include-macro-792499101.html)).

## Assumed, not documented

- `ac:task-id`, `ac:schema-version` and `ac:macro-id` exist, and `complete` is the other status of a task.
  If they are wrong nothing is lost, because unknown parts are kept.

## Not read

- **XWiki's guide to the export format** refuses automated readers. I1 needs it, so someone has to open it in a browser.
- **The bodies that the v2 API accepts.** The reference page needs a browser. F4 needs it.
