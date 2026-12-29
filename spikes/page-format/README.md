# Page format study

Can a page made in Confluence's storage format be edited in Gidora's editor and written back
without losing anything? This is a study for [F3](../../docs/paths/f3-page-format-study.md), not
product code. The [design](../../docs/superpowers/specs/2026-12-28-f3-page-format-study-design.md)
has the results. CI doesn't run it.

```bash
(cd editor && npm ci)
go test .                                   # samples to a document and back, and through the editor
go test . -run XXX -fuzz Fuzz -fuzztime 40s # the same with random changes to the samples
go test . -run XXX -bench . -v              # size and speed of a long page
```

- `storage.go` reads storage format and compares two pages by what they say.
- `doc.go` turns it into a document and back.
- `testdata/` has made-up pages.
- `editor/schema.ts`, `doc.ts` and `pictures.ts` are Gidora's, from
  <https://github.com/occupysaas/gidora>, commit `8fbdf5e2f5da44d9308af10e8fd3e19bff8441af`,
  folder `web/src/richtext`. Only their imports are changed.
