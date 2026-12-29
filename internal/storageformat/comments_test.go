package storageformat

import (
	"strings"
	"testing"
)

const open, end = `<ac:inline-comment-marker ac:ref="r">`, `</ac:inline-comment-marker>`

// brackets writes marks as [ and ].
func brackets(doc *Node) string {
	return strings.NewReplacer(open, "[", end, "]").Replace(ToStorage(doc))
}

func marked(source string) *Node {
	return ToDoc(strings.NewReplacer("[", open, "]", end).Replace(source))
}

func TestCommentMarks(t *testing.T) {
	t.Parallel()
	for source, want := range map[string]string{
		"<p>a [b] c</p>":                       "",
		"<p>[a <strong>b</strong>]</p>":        "<p>[a ][<strong>b</strong>]</p>",
		"<p><strong>a [b]</strong> c</p>":      "<p><strong>a </strong><strong>[b]</strong> c</p>",
		`<p>[a <a href="x">b</a>] c</p>`:       `<p>[a ]<a href="x">[b]</a> c</p>`,
		`<p><a href="x">a [b]</a></p>`:         "",
		"<ul><li>[a]</li></ul>":                "",
		"<h2>[a]</h2><p>[b]</p>":               "",
		`<p>[<ac:emoticon ac:name="x" />]</p>`: "",
	} {
		doc := marked(source)
		if want == "" {
			want = source
		}
		if got := brackets(doc); !Same(got, want) || len(Marked(doc)) != 1 {
			t.Errorf("%s = %s with %v, want %s", source, got, Marked(doc), want)
		}
		if strings.Contains(brackets(viaJSON(t, doc)), "storage") {
			t.Errorf("%s was kept as it is", source)
		}
	}
}

func TestMarkText(t *testing.T) {
	t.Parallel()
	const page = `<h1>One two</h1><p>two <strong>tw</strong>o<br/>end</p><ac:structured-macro ac:name="code"><ac:plain-text-body><![CDATA[two]]></ac:plain-text-body></ac:structured-macro><p>aaa</p>`
	for _, tt := range []struct {
		text         string
		index, count int
		want         string
	}{
		{"two", 0, 3, "<h1>One [two]</h1>"},
		{"two", 2, 3, "<strong>[tw]</strong>[o]"},
		{"o\nend", 0, 1, "</strong>[o][<br/>][end]"},
		{"aa", 1, 2, "<p>a[aa]</p>"},
		{"two", 0, 4, ""}, {"two", 3, 3, ""}, {"two", -1, 3, ""}, {"twotwo", 0, 1, ""}, {"", 0, 0, ""},
	} {
		doc := ToDoc(page)
		done := MarkText(doc, "r", tt.text, tt.index, tt.count)
		if done != (tt.want != "") || !strings.Contains(brackets(doc), tt.want) {
			t.Errorf("%q %d of %d: %v, %s", tt.text, tt.index, tt.count, done, brackets(doc))
		}
		Unmark(doc, "r")
		if !Same(ToStorage(doc), page) {
			t.Errorf("unmarked: %s", ToStorage(doc))
		}
	}
	link := ToDoc(`<p><ac:link><ri:page ri:content-title="A" /><ac:plain-text-link-body><![CDATA[a page]]></ac:plain-text-link-body></ac:link></p>`)
	if !MarkText(link, "r", "page", 0, 1) || !strings.Contains(brackets(link), "<ac:link-body>a [page]</ac:link-body>") {
		t.Errorf("in a link: %s", brackets(link))
	}
}

func TestKeepMarks(t *testing.T) {
	t.Parallel()
	for _, tt := range [][3]string{
		{"<p>a [b] c</p>", "<p>a b c</p><p>b</p>", "<p>a [b] c</p><p>b</p>"},                 // the same line
		{"<p>a [b] c</p>", "<p>x</p><p>now b is here</p>", "<p>x</p><p>now [b] is here</p>"}, // only there
		{"<p>a [b] c</p>", "<p>b or b</p>", "<p>b or b</p>"},                                 // which one?
		{"<p>a [b] c</p>", "<p>a c</p>", "<p>a c</p>"},                                       // gone
		{"<p>a [b] c</p>", "<p>[a] b c</p>", "<p>[a] b c</p>"},                               // has it
		{"<p>b</p><p>[b]</p>", "<p>b</p><p>b</p>", "<p>b</p><p>[b]</p>"},                     // the second
		{"<p>one [two]</p><p>[three] four</p>", "<p>one two</p><p>three four</p>", "<p>one [two]</p><p>[three] four</p>"},
	} {
		after := marked(tt[1])
		KeepMarks(marked(tt[0]), after, []string{"r"})
		if got := brackets(after); got != tt[2] {
			t.Errorf("%s then %s = %s, want %s", tt[0], tt[1], got, tt[2])
		}
	}
}

func TestEmpty(t *testing.T) {
	t.Parallel()
	for source, want := range map[string]bool{"": true, "<p> </p>": true, "<p><br/></p><ul><li></li></ul>": true, "<p>a</p>": false, `<p><ac:emoticon ac:name="x" /></p>`: false, "<hr/>": false} {
		if got := Empty(ToDoc(source)); got != want {
			t.Errorf("Empty(%s) = %v", source, got)
		}
	}
}
