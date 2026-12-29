package storageformat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func samples(t testing.TB) map[string]string {
	files, err := filepath.Glob("testdata/*.xml")
	if err != nil || len(files) == 0 {
		t.Fatal("no samples", err)
	}
	all := map[string]string{}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all[strings.TrimSuffix(filepath.Base(f), ".xml")] = string(text)
	}
	return all
}

func count(n *Node, kinds map[string]int) map[string]int {
	kinds[n.Type]++
	for _, c := range n.Content {
		count(c, kinds)
	}
	return kinds
}

func viaJSON(t testing.TB, doc *Node) *Node {
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var again Node
	if err := json.Unmarshal(text, &again); err != nil {
		t.Fatal(err)
	}
	return &again
}

func TestStoredAndBack(t *testing.T) {
	// How much of each sample is kept as written instead of understood.
	kept := map[string]int{"broken": 1, "layout": 0, "links": 0, "macros": 0, "tables": 1, "tasks": 0, "text": 0}
	for name, source := range samples(t) {
		doc := ToDoc(source)
		if back := ToStorage(viaJSON(t, doc)); !Same(source, back) {
			t.Errorf("%s changed:\n%s\n%s", name, source, back)
		}
		kinds := count(doc, map[string]int{})
		if want, ok := kept[name]; ok && kinds["storage"]+kinds["inlineStorage"] != want {
			t.Errorf("%s: %d parts are kept as written, want %d", name, kinds["storage"]+kinds["inlineStorage"], want)
		}
		t.Log(name, kinds)
	}
}

// Same must notice real differences, or the other tests prove nothing.
func TestSame(t *testing.T) {
	for _, pair := range [][2]string{
		{"<p>a</p>", "<p>b</p>"},
		{"<p>a b</p>", "<p>a  b</p>"},
		{"<p><strong>a</strong></p>", "<p>a</p>"},
		{`<p class="x">a</p>`, "<p>a</p>"},
		{"<p>a</p><p>b</p>", "<p>b</p><p>a</p>"},
		{"<p>a</p>", "<p>a</p><p/>"},
		{`<ac:structured-macro ac:name="x"><ac:parameter ac:name="a">1</ac:parameter></ac:structured-macro>`, `<ac:structured-macro ac:name="x"/>`},
		{"<li>a</li>", "<li><p>a</p></li>"},
	} {
		if Same(pair[0], pair[1]) {
			t.Errorf("no difference seen between %s and %s", pair[0], pair[1])
		}
	}
	if !Same("<p><em><strong>a</strong></em>&nbsp;</p>", "<p><strong><em>a</em></strong>\u00a0</p>\n") {
		t.Error("a difference in writing counts as a change")
	}
}

func TestWordsInUnknownMacroCanBeRead(t *testing.T) {
	doc := ToDoc(samples(t)["macros"])
	last := doc.Content[len(doc.Content)-1]
	if last.Type != "macro" || last.Attrs["name"] != "acme-frame" || last.Content[0].Content[0].Text != "Words inside a macro that nobody knows" {
		t.Errorf("%+v", last)
	}
}

// A long page, to see what reading and writing one costs.
func BenchmarkLongPage(b *testing.B) {
	var all strings.Builder
	for _, name := range []string{"text", "tables", "layout", "macros", "tasks", "links"} {
		all.WriteString(samples(b)[name])
	}
	source := strings.Repeat(all.String(), 100)
	doc := ToDoc(source)
	text, err := json.Marshal(doc)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("to document, checked", func(b *testing.B) {
		b.SetBytes(int64(len(source)))
		for b.Loop() {
			ToDoc(source)
		}
	})
	b.Run("to storage", func(b *testing.B) {
		b.SetBytes(int64(len(source)))
		for b.Loop() {
			ToStorage(doc)
		}
	})
	b.Logf("%d bytes as storage format, %d as a document", len(source), len(text))
}

func FuzzKeepsEverything(f *testing.F) {
	for _, source := range samples(f) {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if !utf8.ValidString(source) {
			t.Skip("neither JSON nor PostgreSQL can hold it: whoever reads an export has to repair it first")
		}
		if back := ToStorage(viaJSON(t, ToDoc(source))); !Same(source, back) {
			t.Errorf("changed:\n%q\n%q", source, back)
		}
	})
}

// Someone could send these to keep the server busy or fill its memory. A slow
// one runs into the time limit of the tests, or out of memory.
func TestHardPages(t *testing.T) {
	const n = 200_000
	for name, source := range map[string]string{
		"spaces between elements": "<p>" + strings.Repeat("<br/> ", n) + "</p>",
		"text in many pieces":     "<p>" + strings.Repeat("<![CDATA[a]]>", n) + "</p>",
		"formatting around much":  `<p><span style="` + strings.Repeat("a", 10_000) + `">` + strings.Repeat("a<br/>", n) + "</span></p>",
		"nested formatting":       "<p>" + strings.Repeat("<strong>", 150) + strings.Repeat("a<br/>", n) + strings.Repeat("</strong>", 150) + "</p>",
		"a link around much":      `<p><ac:link><ri:page ri:content-title="` + strings.Repeat("a", 10_000) + `"/><ac:link-body>` + strings.Repeat("a<br/>", n) + "</ac:link-body></ac:link></p>",
		"nested too deeply":       strings.Repeat("<div>", 10_000) + strings.Repeat("</div>", 10_000),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			doc := ToDoc(source)
			text, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			if len(text) > 4*mostFormatting {
				t.Errorf("%d bytes became %d", len(source), len(text))
			}
			if !Same(source, ToStorage(doc)) {
				t.Error("it changed")
			}
		})
	}
}

func TestCheck(t *testing.T) {
	for name, source := range samples(t) {
		if err := Check(viaJSON(t, ToDoc(source))); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, text := range []string{
		`null`,
		`{"type":"paragraph"}`,
		`{"type":"doc","content":[null]}`,
		`{"type":"doc","content":[{"type":"script"}]}`,
		`{"type":"doc","content":[{"type":"storage","attrs":{"name":"p","source":"<p>"}}]}`,
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"format","attrs":{"name":"b><p"}}]}]}]}`,
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"\u0001"}]}]}`,
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"blink"}]}]}]}`,
		`{"type":"doc","content":[{"type":"heading","attrs":{"level":7}}]}`,
	} {
		var doc *Node
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatal(err)
		}
		if Check(doc) == nil {
			t.Errorf("%s is accepted", text)
		}
	}
}
