package storageformat

import "testing"

func TestPagesInMacros(t *testing.T) {
	t.Parallel()
	macro := func(name, parameter string) string {
		return `<ac:structured-macro ac:name="` + name + `">` + parameter + `</ac:structured-macro>`
	}
	for _, c := range []struct{ source, space, title, renamed string }{
		{macro("include", `<ac:parameter ac:name="">Plan</ac:parameter>`), "", "Plan", macro("include", `<ac:parameter ac:name="">A &amp; B</ac:parameter>`)},
		{macro("include", `<ac:parameter ac:name="">WORK:Plan: one</ac:parameter>`), "WORK", "Plan: one", macro("include", `<ac:parameter ac:name="">NEW:A &amp; B</ac:parameter>`)},
		{macro("include", `<ac:parameter ac:name="">Step: one</ac:parameter>`), "", "Step: one", macro("include", `<ac:parameter ac:name="">A &amp; B</ac:parameter>`)},
		{macro("excerpt-include", `<ac:parameter ac:name=""><ac:link><ri:page ri:content-title="Plan" ri:space-key="WORK"/></ac:link></ac:parameter>`), "WORK", "Plan",
			macro("excerpt-include", `<ac:parameter ac:name=""><ac:link><ri:page ri:content-title="A &amp; B" ri:space-key="NEW"/></ac:link></ac:parameter>`)},
		{macro("children", `<ac:parameter ac:name="page"><ac:link><ri:page ri:content-title="a>b"></ri:page></ac:link></ac:parameter>`), "", "a>b",
			macro("children", `<ac:parameter ac:name="page"><ac:link><ri:page ri:content-title="A &amp; B"></ri:page></ac:link></ac:parameter>`)},
	} {
		doc, n := ToDoc(c.source), 0
		for l := range Links(doc) {
			n++
			if l.Space != c.space || l.Title != c.title {
				t.Errorf("%s names %q %q", c.source, l.Space, l.Title)
			}
			l.Lead("7", "x")
			l.Rename("NEW", "A & B")
		}
		if got := ToStorage(doc); n != 1 || !Same(got, c.renamed) {
			t.Errorf("%d pages in %s\ngot  %s\nwant %s", n, c.source, got, c.renamed)
		}
	}
	for _, source := range []string{macro("children", ""), macro("children", `<ac:parameter ac:name="page">/</ac:parameter>`), macro("include", ""),
		macro("include", `<ac:parameter ac:name=""><ri:user ri:userkey="x"/></ac:parameter>`), macro("other", `<ac:parameter ac:name="">Plan</ac:parameter>`)} {
		for l := range Links(ToDoc(source)) {
			t.Errorf("%s names %q", source, l.Title)
		}
	}
	// A title that looks like one with a space needs its space.
	doc := ToDoc(macro("include", `<ac:parameter ac:name="">Plan</ac:parameter>`))
	for l := range Links(doc) {
		l.Rename("WORK", "Q1:Plan")
	}
	for l := range Links(doc) {
		if l.Space != "WORK" || l.Title != "Q1:Plan" {
			t.Errorf("renamed to %q %q", l.Space, l.Title)
		}
	}
}

func TestAnchorIsPartOfItsLine(t *testing.T) {
	t.Parallel()
	source := `<p>a <strong>b</strong> <ac:structured-macro ac:name="anchor"><ac:parameter ac:name="">x</ac:parameter></ac:structured-macro> c</p>`
	if doc := ToDoc(source); len(doc.Content[0].Content) != 5 || !Same(source, ToStorage(doc)) {
		t.Errorf("%+v", doc.Content[0])
	}
}
